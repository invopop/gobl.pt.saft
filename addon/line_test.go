package addon_test

import (
	"testing"

	_ "github.com/invopop/gobl"
	"github.com/invopop/gobl.pt.saft/addon"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/norm"
	"github.com/invopop/gobl/num"
	"github.com/invopop/gobl/org"
	"github.com/invopop/gobl/rules"
	"github.com/invopop/gobl/tax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLineNormalization(t *testing.T) {

	t.Run("nil line", func(t *testing.T) {
		assert.NotPanics(t, func() {
			var line *bill.Line
			norm.Normalize(line, tax.AddonContext(addon.V1))
		})
	})

	t.Run("line with no taxes", func(t *testing.T) {
		line := new(bill.Line)
		norm.Normalize(line, tax.AddonContext(addon.V1))
		assert.Nil(t, line.Notes)
	})

	t.Run("line with nil tax", func(t *testing.T) {
		line := &bill.Line{
			Taxes: tax.Set{nil},
		}
		norm.Normalize(line, tax.AddonContext(addon.V1))
		assert.Nil(t, line.Notes)
	})

	t.Run("line with taxes but no exemption", func(t *testing.T) {
		line := &bill.Line{
			Taxes: tax.Set{
				{
					Category: tax.CategoryVAT,
					Rate:     tax.RateGeneral,
					Percent:  num.NewPercentage(210, 3),
				},
			},
		}

		norm.Normalize(line, tax.AddonContext(addon.V1))
		assert.Nil(t, line.Notes)
	})

	t.Run("line with exemption extension", func(t *testing.T) {
		line := &bill.Line{
			Taxes: tax.Set{
				{
					Category: tax.CategoryVAT,
					Ext: tax.ExtensionsOf(cbc.CodeMap{
						addon.ExtKeyExemption: "M04",
					}),
				},
			},
		}

		norm.Normalize(line, tax.AddonContext(addon.V1))
		require.Len(t, line.Notes, 1)

		note := line.Notes[0]
		assert.Equal(t, org.NoteKeyLegal, note.Key)
		assert.Equal(t, "M04", note.Code.String())
		assert.Equal(t, addon.ExtKeyExemption, note.Src)
		assert.Equal(t, "Artigo 13.º do CIVA", note.Text)
	})

	t.Run("line with existing notes", func(t *testing.T) {
		line := &bill.Line{
			Notes: []*org.Note{
				{
					Key:  org.NoteKeyGeneral,
					Text: "Existing note",
				},
			},
			Taxes: tax.Set{
				{
					Category: tax.CategoryVAT,
					Ext: tax.ExtensionsOf(cbc.CodeMap{
						addon.ExtKeyExemption: "M04",
					}),
				},
			},
		}

		norm.Normalize(line, tax.AddonContext(addon.V1))
		require.Len(t, line.Notes, 2)

		// The existing note is preserved
		assert.Equal(t, "Existing note", line.Notes[0].Text)

		// The new exemption note is added
		exemptionNote := line.Notes[1]
		assert.Equal(t, org.NoteKeyLegal, exemptionNote.Key)
		assert.Equal(t, "M04", exemptionNote.Code.String())
		assert.Equal(t, addon.ExtKeyExemption, exemptionNote.Src)
		assert.Equal(t, "Artigo 13.º do CIVA", exemptionNote.Text)
	})

	t.Run("duplicate exemption prevention", func(t *testing.T) {
		line := &bill.Line{
			Notes: []*org.Note{
				{
					Key:  org.NoteKeyLegal,
					Code: "M03", // Code doesn't need to match. Validation will check this.
					Src:  addon.ExtKeyExemption,
					Text: "Artigo 13.º do CIVA",
				},
			},
			Taxes: tax.Set{
				{
					Category: tax.CategoryVAT,
					Ext: tax.ExtensionsOf(cbc.CodeMap{
						addon.ExtKeyExemption: "M04",
					}),
				},
			},
		}

		norm.Normalize(line, tax.AddonContext(addon.V1))
		require.Len(t, line.Notes, 1) // Should not add duplicate

		note := line.Notes[0]
		assert.Equal(t, "M03", note.Code.String())
		assert.Equal(t, "Artigo 13.º do CIVA", note.Text)
	})

	t.Run("invalid exemption code", func(t *testing.T) {
		line := &bill.Line{
			Taxes: tax.Set{
				{
					Category: tax.CategoryVAT,
					Ext: tax.ExtensionsOf(cbc.CodeMap{
						addon.ExtKeyExemption: "INVALID",
					}),
				},
			},
		}

		norm.Normalize(line, tax.AddonContext(addon.V1))
		assert.Nil(t, line.Notes) // Should not add note for invalid code
	})
}

func TestLineValidation(t *testing.T) {
	t.Run("nil line", func(t *testing.T) {
		var line *bill.Line
		assert.NoError(t, rules.Validate(line, withAddonContext()))
	})

	t.Run("valid line", func(t *testing.T) {
		line := validLine()
		assert.NoError(t, rules.Validate(line, withAddonContext()))
	})

	t.Run("line with valid exemption note", func(t *testing.T) {
		line := validLine()
		line.Taxes = tax.Set{
			{
				Category: tax.CategoryVAT,
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					addon.ExtKeyExemption: "M04",
					addon.ExtKeyTaxRate:   addon.TaxRateExempt,
					"pt-region":           "PT",
				}),
			},
		}
		line.Notes = []*org.Note{
			{
				Key:  org.NoteKeyLegal,
				Src:  addon.ExtKeyExemption,
				Code: "M04",
				Text: "Artigo 13.º do CIVA",
			},
		}
		assert.NoError(t, rules.Validate(line, withAddonContext()))
	})

	t.Run("line missing exemption note", func(t *testing.T) {
		line := validLine()
		line.Taxes = tax.Set{
			{
				Category: tax.CategoryVAT,
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					addon.ExtKeyExemption: "M04",
				}),
			},
		}
		err := rules.Validate(line, withAddonContext())
		assert.ErrorContains(t, err, "exemption notes invalid")
	})

	t.Run("line with unexpected exemption note", func(t *testing.T) {
		line := validLine()
		line.Notes = []*org.Note{
			{
				Key:  org.NoteKeyLegal,
				Src:  addon.ExtKeyExemption,
				Code: "M04",
				Text: "Artigo 13.º do CIVA",
			},
		}
		err := rules.Validate(line, withAddonContext())
		assert.ErrorContains(t, err, "exemption notes invalid")
	})

	t.Run("line with mismatched exemption note code", func(t *testing.T) {
		line := validLine()
		line.Taxes = tax.Set{
			{
				Category: tax.CategoryVAT,
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					addon.ExtKeyExemption: "M04",
				}),
			},
		}
		line.Notes = []*org.Note{
			{
				Key:  org.NoteKeyLegal,
				Src:  addon.ExtKeyExemption,
				Code: "M01",
				Text: "Artigo 13.º do CIVA",
			},
		}
		err := rules.Validate(line, withAddonContext())
		assert.ErrorContains(t, err, "exemption notes invalid")
	})

	t.Run("VAT-only line with zero price", func(t *testing.T) {
		line := validLine()
		line.Item.Price = num.NewAmount(0, 2)
		line.Sum = num.NewAmount(0, 2)
		line.Total = num.NewAmount(0, 2)
		line.Taxes = tax.Set{
			{
				Category: tax.CategoryVAT,
				Key:      tax.KeyStandard,
				Percent:  num.NewPercentage(230, 3),
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					"pt-region":            "PT",
					addon.ExtKeyTaxRate:    addon.TaxRateNormal,
					addon.ExtKeyTaxPayable: "17.00",
				}),
			},
		}
		assert.NoError(t, rules.Validate(line, withAddonContext()))
	})

	t.Run("VAT-only line with price", func(t *testing.T) {
		line := validLine()
		line.Item.Price = num.NewAmount(1000, 2)
		line.Taxes = tax.Set{
			{
				Category: tax.CategoryVAT,
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					addon.ExtKeyTaxPayable: "17.00",
				}),
			},
		}
		err := rules.Validate(line, withAddonContext())
		assert.ErrorContains(t, err, "must be 0 when 'pt-saft-tax-payable' is set")
	})

	t.Run("VAT-only line with zero price and a charge", func(t *testing.T) {
		line := validLine()
		line.Item.Price = num.NewAmount(0, 2)
		line.Sum = num.NewAmount(0, 2)
		line.Total = num.NewAmount(500, 2)
		line.Charges = []*bill.LineCharge{
			{Amount: num.MakeAmount(500, 2)},
		}
		line.Taxes = tax.Set{
			{
				Category: tax.CategoryVAT,
				Key:      tax.KeyStandard,
				Percent:  num.NewPercentage(230, 3),
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					"pt-region":            "PT",
					addon.ExtKeyTaxRate:    addon.TaxRateNormal,
					addon.ExtKeyTaxPayable: "17.00",
				}),
			},
		}
		err := rules.Validate(line, withAddonContext())
		assert.ErrorContains(t, err, "total")
		assert.ErrorContains(t, err, "must be 0 when 'pt-saft-tax-payable' is set")
	})

	t.Run("line with too many exemption notes", func(t *testing.T) {
		line := validLine()
		line.Taxes = tax.Set{
			{
				Category: tax.CategoryVAT,
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					addon.ExtKeyExemption: "M04",
				}),
			},
		}
		line.Notes = []*org.Note{
			{
				Key:  org.NoteKeyLegal,
				Src:  addon.ExtKeyExemption,
				Code: "M04",
				Text: "Artigo 13.º do CIVA",
			},
			{
				Key:  org.NoteKeyLegal,
				Src:  addon.ExtKeyExemption,
				Code: "M04",
				Text: "Duplicate exemption note",
			},
		}
		err := rules.Validate(line, withAddonContext())
		assert.ErrorContains(t, err, "exemption notes invalid")
	})

	t.Run("negative sum", func(t *testing.T) {
		line := validLine()
		line.Sum = num.NewAmount(-10, 2)
		assert.ErrorContains(t, rules.Validate(line, withAddonContext()), "must be no less than 0")
	})

	t.Run("negative total", func(t *testing.T) {
		line := validLine()
		line.Total = num.NewAmount(-10, 2)
		assert.ErrorContains(t, rules.Validate(line, withAddonContext()), "must be no less than 0")
	})

	t.Run("valid discount", func(t *testing.T) {
		line := validLine()
		line.Discounts = []*bill.LineDiscount{
			{
				Amount: num.MakeAmount(10, 2),
			},
		}
		require.NoError(t, rules.Validate(line, withAddonContext()))
	})

	t.Run("negative discount amount", func(t *testing.T) {
		line := validLine()
		line.Discounts = []*bill.LineDiscount{
			{
				Amount: num.MakeAmount(-10, 2),
			},
		}
		assert.ErrorContains(t, rules.Validate(line, withAddonContext()), "must be no less than 0")
	})

	t.Run("nil discount", func(t *testing.T) {
		line := validLine()
		line.Discounts = []*bill.LineDiscount{nil}
		require.NoError(t, rules.Validate(line, withAddonContext()))
	})

	t.Run("negative quantity", func(t *testing.T) {
		line := validLine()
		line.Quantity = num.MakeAmount(-10, 0)
		assert.ErrorContains(t, rules.Validate(line, withAddonContext()), "must be greater than 0")
	})

	t.Run("zero quantity", func(t *testing.T) {
		line := validLine()
		line.Quantity = num.AmountZero
		assert.ErrorContains(t, rules.Validate(line, withAddonContext()), "must be greater than 0")
	})
}

func validLine() *bill.Line {
	return &bill.Line{
		Index:    1,
		Quantity: num.MakeAmount(1, 0),
		Item: &org.Item{
			Name: "Test Item",
			Unit: "one",
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				addon.ExtKeyProductType: addon.ProductTypeService,
			}),
		},
	}
}
