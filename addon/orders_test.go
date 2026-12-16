package addon_test

import (
	"testing"
	"time"

	"github.com/invopop/gobl.pt.saft/addon"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/cal"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/norm"
	"github.com/invopop/gobl/num"
	"github.com/invopop/gobl/org"
	"github.com/invopop/gobl/rules"
	"github.com/invopop/gobl/tax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOrderValidation(t *testing.T) {
	t.Run("valid order", func(t *testing.T) {
		ord := validOrder()
		require.NoError(t, rules.Validate(ord, withAddonContext()))
	})

	t.Run("missing work type", func(t *testing.T) {
		ord := validOrder()

		ord.Tax = nil
		assert.ErrorContains(t, rules.Validate(ord, withAddonContext()), "tax requires 'pt-saft-work-type' extension")

		ord.Tax = new(bill.Tax)
		assert.ErrorContains(t, rules.Validate(ord, withAddonContext()), "tax requires 'pt-saft-work-type' extension")
	})

	t.Run("invalid work type", func(t *testing.T) {
		ord := validOrder()

		ord.Tax.Ext = tax.ExtensionsOf(cbc.CodeMap{
			addon.ExtKeyWorkType: addon.WorkTypeProforma,
		})

		assert.ErrorContains(t, rules.Validate(ord, withAddonContext()), "work type must not be an invoice work type")
	})

	t.Run("missing VAT category in lines", func(t *testing.T) {
		ord := validOrder()

		ord.Lines[0].Taxes = nil
		assert.ErrorContains(t, rules.Validate(ord, withAddonContext()), "line taxes must include VAT category")
	})

	t.Run("missing value date", func(t *testing.T) {
		ord := validOrder()
		ord.ValueDate = nil
		assert.ErrorContains(t, rules.Validate(ord, withAddonContext()), "cannot be blank")
	})

	t.Run("missing source", func(t *testing.T) {
		ord := validOrder()
		ord.Tax.Ext = ord.Tax.Ext.Delete(addon.ExtKeySource)
		assert.ErrorContains(t, rules.Validate(ord, withAddonContext()), "tax requires 'pt-saft-source' extension")
	})

	t.Run("missing source ref when source is not produced", func(t *testing.T) {
		ord := validOrder()
		ord.Tax.Ext = ord.Tax.Ext.Set(addon.ExtKeySource, addon.SourceBillingManual)
		assert.ErrorContains(t, rules.Validate(ord, withAddonContext()), "tax requires 'pt-saft-source-ref' extension when source is not produced")
	})

	t.Run("invalid source ref format", func(t *testing.T) {
		ord := validOrder()
		ord.Tax.Ext = ord.Tax.Ext.
			Set(addon.ExtKeySource, addon.SourceBillingManual).
			Set(addon.ExtKeySourceRef, "not a valid ref")
		assert.ErrorContains(t, rules.Validate(ord, withAddonContext()), "source ref format is invalid")
	})

	t.Run("valid source ref for a manual order", func(t *testing.T) {
		ord := validOrder()
		ord.Tax.Ext = ord.Tax.Ext.
			Set(addon.ExtKeySource, addon.SourceBillingManual).
			Set(addon.ExtKeySourceRef, "NEM SERIES-A/1")
		require.NoError(t, rules.Validate(ord, withAddonContext()))
	})

	t.Run("negative total", func(t *testing.T) {
		ord := validOrder()
		ord.Totals = &bill.Totals{Total: num.MakeAmount(-100, 2)}
		assert.ErrorContains(t, rules.Validate(ord, withAddonContext()), "must be no less than 0")
	})
}

func TestOrderNormalization(t *testing.T) {

	t.Run("nil order", func(t *testing.T) {
		assert.NotPanics(t, func() {
			var inv *bill.Order
			norm.Normalize(inv, tax.AddonContext(addon.V1))
		})
	})

	t.Run("purchase order type", func(t *testing.T) {
		ord := &bill.Order{
			Type: bill.OrderTypePurchase,
		}
		norm.Normalize(ord, tax.AddonContext(addon.V1))
		require.NotNil(t, ord.Tax)
		require.NotNil(t, ord.Tax.Ext)
		assert.Equal(t, addon.WorkTypePurchaseOrder, ord.Tax.Ext.Get(addon.ExtKeyWorkType))
	})

	t.Run("quote order type", func(t *testing.T) {
		ord := &bill.Order{
			Type: bill.OrderTypeQuote,
		}
		norm.Normalize(ord, tax.AddonContext(addon.V1))
		require.NotNil(t, ord.Tax)
		require.NotNil(t, ord.Tax.Ext)
		assert.Equal(t, addon.WorkTypeBudgets, ord.Tax.Ext.Get(addon.ExtKeyWorkType))
	})

	t.Run("defaults the source to produced", func(t *testing.T) {
		ord := &bill.Order{
			Type: bill.OrderTypePurchase,
		}
		norm.Normalize(ord, tax.AddonContext(addon.V1))
		require.NotNil(t, ord.Tax)
		assert.Equal(t, addon.SourceBillingProduced, ord.Tax.Ext.Get(addon.ExtKeySource))
	})

	t.Run("keeps an explicit source", func(t *testing.T) {
		ord := &bill.Order{
			Type: bill.OrderTypePurchase,
			Tax: &bill.Tax{
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					addon.ExtKeySource: addon.SourceBillingManual,
				}),
			},
		}
		norm.Normalize(ord, tax.AddonContext(addon.V1))
		assert.Equal(t, addon.SourceBillingManual, ord.Tax.Ext.Get(addon.ExtKeySource))
	})

	t.Run("sale order type has no work type of its own", func(t *testing.T) {
		ord := &bill.Order{
			Type: bill.OrderTypeSale,
		}
		norm.Normalize(ord, tax.AddonContext(addon.V1))
		require.NotNil(t, ord.Tax)
		assert.Empty(t, ord.Tax.Ext.Get(addon.ExtKeyWorkType))
	})

	t.Run("sale order type keeps an explicit work type", func(t *testing.T) {
		ord := &bill.Order{
			Type: bill.OrderTypeSale,
			Tax: &bill.Tax{
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					addon.ExtKeyWorkType: addon.WorkTypeOther,
				}),
			},
		}
		norm.Normalize(ord, tax.AddonContext(addon.V1))
		assert.Equal(t, addon.WorkTypeOther, ord.Tax.Ext.Get(addon.ExtKeyWorkType))
	})

	t.Run("respect existing value", func(t *testing.T) {
		ord := &bill.Order{
			Type: bill.OrderTypePurchase,
			Tax: &bill.Tax{
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					addon.ExtKeyWorkType: addon.WorkTypeOther,
				}),
			},
		}
		norm.Normalize(ord, tax.AddonContext(addon.V1))
		assert.Equal(t, addon.WorkTypeOther, ord.Tax.Ext.Get(addon.ExtKeyWorkType))
	})

	t.Run("sets default value date from issue date", func(t *testing.T) {
		ord := validOrder()
		ord.ValueDate = nil
		norm.Normalize(ord, tax.AddonContext(addon.V1))
		assert.Equal(t, &ord.IssueDate, ord.ValueDate)
	})

	t.Run("sets default value date from operation date", func(t *testing.T) {
		ord := validOrder()
		ord.OperationDate = cal.NewDate(2024, 12, 2)
		ord.ValueDate = nil
		norm.Normalize(ord, tax.AddonContext(addon.V1))
		assert.Equal(t, ord.OperationDate, ord.ValueDate)
	})

	t.Run("keeps existing value date", func(t *testing.T) {
		ord := validOrder()
		ord.ValueDate = cal.NewDate(2024, 12, 2)
		norm.Normalize(ord, tax.AddonContext(addon.V1))
		assert.Equal(t, cal.NewDate(2024, 12, 2), ord.ValueDate)
	})

	t.Run("sets today as value date when no issue date is set", func(t *testing.T) {
		ord := validOrder()
		ord.IssueDate = cal.Date{}
		ord.ValueDate = nil

		norm.Normalize(ord, tax.AddonContext(addon.V1))

		loc, err := time.LoadLocation("Europe/Lisbon")
		require.NoError(t, err)
		today := cal.TodayIn(loc)
		assert.Equal(t, &today, ord.ValueDate)
	})

}

// deductionOrder returns an order of the given work type with two advance payment
// invoices as preceding documents and one deduction for each of them.
func deductionOrder(typ cbc.Code) *bill.Order {
	ord := validOrder()
	ord.Type = bill.OrderTypeSale
	ord.Series = cbc.Code(typ.String() + " SERIES-A")
	ord.Tax.Ext = ord.Tax.Ext.Set(addon.ExtKeyWorkType, typ)
	ord.Preceding = []*org.DocumentRef{
		{Series: "FR SERIES-A", Code: "1", IssueDate: cal.NewDate(2022, 12, 1)},
		{Series: "FR SERIES-A", Code: "2", IssueDate: cal.NewDate(2022, 12, 2)},
	}
	ord.Discounts = []*bill.Discount{
		deduction(1000, "FR SERIES-A/1"),
		deduction(2000, "FR SERIES-A/2"),
	}
	return ord
}

func TestOrderDeductionNormalization(t *testing.T) {
	t.Run("defaults reference to the only preceding document", func(t *testing.T) {
		ord := deductionOrder(addon.WorkTypeOther)
		ord.Preceding = ord.Preceding[:1]
		ord.Discounts = []*bill.Discount{deduction(1000, "")}
		require.NoError(t, ord.Calculate())
		assert.Equal(t, "FR SERIES-A/1", ord.Discounts[0].Ext.Get(addon.ExtKeyReference).String())
	})

	t.Run("keeps an explicit reference", func(t *testing.T) {
		ord := deductionOrder(addon.WorkTypeOther)
		ord.Preceding = ord.Preceding[:1]
		ord.Discounts = []*bill.Discount{deduction(1000, "FR SERIES-A/9")}
		require.NoError(t, ord.Calculate())
		assert.Equal(t, "FR SERIES-A/9", ord.Discounts[0].Ext.Get(addon.ExtKeyReference).String())
	})

	t.Run("no default with several preceding documents", func(t *testing.T) {
		ord := deductionOrder(addon.WorkTypeOther)
		ord.Discounts[0].Ext = tax.Extensions{}
		require.NoError(t, ord.Calculate())
		assert.False(t, ord.Discounts[0].Ext.Has(addon.ExtKeyReference))
	})

	t.Run("other discounts untouched", func(t *testing.T) {
		ord := deductionOrder(addon.WorkTypeOther)
		ord.Preceding = ord.Preceding[:1]
		ord.Discounts = []*bill.Discount{{Reason: "Promo", Amount: num.MakeAmount(1000, 2)}}
		require.NoError(t, ord.Calculate())
		assert.False(t, ord.Discounts[0].Ext.Has(addon.ExtKeyReference))
	})
}

func TestOrderDeductionValidation(t *testing.T) {
	t.Run("valid deductions in supported work types", func(t *testing.T) {
		for _, typ := range []cbc.Code{
			addon.WorkTypeOther,
		} {
			ord := deductionOrder(typ)
			require.NoError(t, ord.Calculate())
			assert.NoError(t, rules.Validate(ord), typ)
			assert.Equal(t, "70.00", ord.Totals.Total.String())
		}
	})

	t.Run("valid deduction without reference and one preceding", func(t *testing.T) {
		ord := deductionOrder(addon.WorkTypeOther)
		ord.Preceding = ord.Preceding[:1]
		ord.Discounts = []*bill.Discount{deduction(1000, "")}
		require.NoError(t, ord.Calculate())
		assert.NoError(t, rules.Validate(ord))
	})

	t.Run("deductions in unsupported work types", func(t *testing.T) {
		for _, typ := range []cbc.Code{
			addon.WorkTypeBudgets,
			addon.WorkTypePurchaseOrder,
			addon.WorkTypeWorksheets,
			addon.WorkTypeTableQueries,
			addon.WorkTypeDocuments,
			addon.WorkTypePremium,
			addon.WorkTypeChargeback,
			addon.WorkTypeCoInsurers,
			addon.WorkTypeLeadCoInsurer,
			addon.WorkTypeReinsurance,
		} {
			ord := deductionOrder(typ)
			require.NoError(t, ord.Calculate())
			assert.ErrorContains(t, rules.Validate(ord), "[GOBL-PT-SAFT-BILL-ORDER-11] discount deductions are only supported in other work documents (OU)", typ)
		}
	})

	t.Run("other discounts in unsupported work types", func(t *testing.T) {
		ord := deductionOrder(addon.WorkTypeDocuments)
		ord.Preceding = nil
		ord.Discounts = []*bill.Discount{{Reason: "Promo", Amount: num.MakeAmount(1000, 2)}}
		require.NoError(t, ord.Calculate())
		assert.NoError(t, rules.Validate(ord))
	})

	t.Run("deduction without preceding documents", func(t *testing.T) {
		ord := deductionOrder(addon.WorkTypeOther)
		ord.Preceding = nil
		ord.Discounts = []*bill.Discount{deduction(1000, "")}
		require.NoError(t, ord.Calculate())
		assert.ErrorContains(t, rules.Validate(ord), "[GOBL-PT-SAFT-BILL-ORDER-12] ($.preceding) discount deductions require a preceding document")
	})

	t.Run("missing reference with several preceding documents", func(t *testing.T) {
		ord := deductionOrder(addon.WorkTypeOther)
		ord.Discounts[1].Ext = tax.Extensions{}
		require.NoError(t, ord.Calculate())
		assert.ErrorContains(t, rules.Validate(ord), "[GOBL-PT-SAFT-BILL-DISCOUNT-04] ($.discounts[1].ext) discount deductions require 'pt-saft-reference' extension")
	})

	t.Run("reference not in preceding documents", func(t *testing.T) {
		ord := deductionOrder(addon.WorkTypeOther)
		ord.Discounts[1] = deduction(2000, "FR SERIES-A/3")
		require.NoError(t, ord.Calculate())
		assert.ErrorContains(t, rules.Validate(ord), "[GOBL-PT-SAFT-BILL-ORDER-13] discount deduction 'pt-saft-reference' must match a preceding document")
	})

	t.Run("reference to a document that is not an invoice", func(t *testing.T) {
		ord := deductionOrder(addon.WorkTypeOther)
		ord.Preceding[1] = &org.DocumentRef{Series: "PF SERIES-A", Code: "1"}
		ord.Discounts[1] = deduction(2000, "PF SERIES-A/1")
		require.NoError(t, ord.Calculate())
		assert.ErrorContains(t, rules.Validate(ord), "[GOBL-PT-SAFT-BILL-DISCOUNT-03] ($.discounts[1].ext) discount deduction preceding document must be an invoice (FT, FS, FR)")
	})

	t.Run("deduction with zero amount", func(t *testing.T) {
		ord := deductionOrder(addon.WorkTypeOther)
		ord.Discounts[0].Amount = num.MakeAmount(0, 2)
		require.NoError(t, ord.Calculate())
		assert.ErrorContains(t, rules.Validate(ord), "[GOBL-PT-SAFT-BILL-DISCOUNT-02] ($.discounts[0].amount) discount deduction amount must be greater than 0")
	})
}

func validOrder() *bill.Order {
	return &bill.Order{
		Regime: tax.WithRegime("PT"),
		Addons: tax.WithAddons(addon.V1),
		Type:   bill.OrderTypePurchase,
		Tax: &bill.Tax{
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				addon.ExtKeySource:   addon.SourceBillingProduced,
				addon.ExtKeyWorkType: addon.WorkTypePurchaseOrder,
			}),
		},
		Supplier: &org.Party{
			TaxID: &tax.Identity{
				Code:    "123456789",
				Country: "PT",
			},
			Name: "Test Supplier",
		},
		Customer: &org.Party{
			Name: "Test Customer",
		},
		Series:    "NE SERIES-A",
		Code:      "123",
		Currency:  "EUR",
		IssueDate: cal.MakeDate(2023, 1, 1),
		ValueDate: cal.NewDate(2022, 12, 31),
		Lines:     validOrderLines(),
	}
}

func validOrderLines() []*bill.Line {
	return []*bill.Line{
		{
			Index:    1,
			Quantity: num.MakeAmount(1, 0),
			Sum:      num.NewAmount(100, 0),
			Total:    num.NewAmount(100, 0),
			Item: &org.Item{
				Name:  "Test Item",
				Price: num.NewAmount(100, 0),
				Unit:  "one",
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					addon.ExtKeyProductType: addon.ProductTypeService,
				}),
			},
			Taxes: tax.Set{
				{
					Category: "VAT",
					Percent:  num.NewPercentage(230, 3),
					Ext: tax.ExtensionsOf(cbc.CodeMap{
						"pt-region":         "PT",
						addon.ExtKeyTaxRate: addon.TaxRateNormal,
					}),
				},
			},
		},
	}
}
