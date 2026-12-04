package addon_test

import (
	"testing"

	"github.com/invopop/gobl.pt.saft/addon"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/cal"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/num"
	"github.com/invopop/gobl/org"
	"github.com/invopop/gobl/rules"
	"github.com/invopop/gobl/tax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// deductionInvoice returns an invoice with two advance payment invoices as preceding
// documents and one deduction for each of them.
func deductionInvoice() *bill.Invoice {
	inv := validInvoice()
	inv.Preceding = []*org.DocumentRef{
		{Series: "FT SERIES-A", Code: "1", IssueDate: cal.NewDate(2022, 12, 1)},
		{Series: "FT SERIES-A", Code: "2", IssueDate: cal.NewDate(2022, 12, 2)},
	}
	inv.Discounts = []*bill.Discount{
		deduction(1000, "FT SERIES-A/1"),
		deduction(2000, "FT SERIES-A/2"),
	}
	return inv
}

// deduction returns an advance payment deduction for the given amount in cents and reference.
func deduction(cents int64, ref cbc.Code) *bill.Discount {
	d := &bill.Discount{
		Key:    addon.DiscountKeyDeduction,
		Reason: "Deposit",
		Amount: num.MakeAmount(cents, 2),
		Taxes:  tax.Set{{Category: tax.CategoryVAT, Rate: "general"}},
	}
	if ref != "" {
		d.Ext = tax.ExtensionsOf(cbc.CodeMap{addon.ExtKeyReference: ref})
	}
	return d
}

func TestDeductionNormalization(t *testing.T) {
	t.Run("defaults reference to the only preceding document", func(t *testing.T) {
		inv := validInvoice()
		inv.Preceding = []*org.DocumentRef{{Series: "FT SERIES-A", Code: "1"}}
		inv.Discounts = []*bill.Discount{deduction(1000, "")}
		require.NoError(t, inv.Calculate())
		assert.Equal(t, "FT SERIES-A/1", inv.Discounts[0].Ext.Get(addon.ExtKeyReference).String())
	})

	t.Run("keeps an explicit reference", func(t *testing.T) {
		inv := validInvoice()
		inv.Preceding = []*org.DocumentRef{{Series: "FT SERIES-A", Code: "1"}}
		inv.Discounts = []*bill.Discount{deduction(1000, "FT SERIES-A/9")}
		require.NoError(t, inv.Calculate())
		assert.Equal(t, "FT SERIES-A/9", inv.Discounts[0].Ext.Get(addon.ExtKeyReference).String())
	})

	t.Run("no default with several preceding documents", func(t *testing.T) {
		inv := deductionInvoice()
		inv.Discounts[0].Ext = tax.Extensions{}
		require.NoError(t, inv.Calculate())
		assert.False(t, inv.Discounts[0].Ext.Has(addon.ExtKeyReference))
	})

	t.Run("other discounts untouched", func(t *testing.T) {
		inv := validInvoice()
		inv.Preceding = []*org.DocumentRef{{Series: "FT SERIES-A", Code: "1"}}
		inv.Discounts = []*bill.Discount{{Reason: "Promo", Amount: num.MakeAmount(1000, 2)}}
		require.NoError(t, inv.Calculate())
		assert.False(t, inv.Discounts[0].Ext.Has(addon.ExtKeyReference))
	})
}

func TestDeductionValidation(t *testing.T) {
	t.Run("valid deductions on several preceding documents", func(t *testing.T) {
		inv := deductionInvoice()
		require.NoError(t, inv.Calculate())
		require.NoError(t, rules.Validate(inv))
	})

	t.Run("valid deduction without reference and one preceding", func(t *testing.T) {
		inv := validInvoice()
		inv.Preceding = []*org.DocumentRef{{Series: "FT SERIES-A", Code: "1"}}
		inv.Discounts = []*bill.Discount{deduction(1000, "")}
		require.NoError(t, inv.Calculate())
		require.NoError(t, rules.Validate(inv))
	})

	t.Run("valid deductions in simplified and invoice-receipt", func(t *testing.T) {
		for _, typ := range []cbc.Code{addon.InvoiceTypeSimplified, addon.InvoiceTypeInvoiceReceipt} {
			inv := deductionInvoice()
			inv.Series = cbc.Code(typ.String() + " SERIES-A")
			require.NoError(t, inv.Calculate())
			inv.Tax.Ext = inv.Tax.Ext.Set(addon.ExtKeyInvoiceType, typ)
			if typ == addon.InvoiceTypeInvoiceReceipt {
				inv.Totals.Due = num.NewAmount(0, 2)
			}
			assert.NoError(t, rules.Validate(inv), typ)
		}
	})

	t.Run("several preceding documents without deductions", func(t *testing.T) {
		inv := deductionInvoice()
		inv.Discounts = nil
		require.NoError(t, inv.Calculate())
		assert.ErrorContains(t, rules.Validate(inv), "[GOBL-PT-SAFT-BILL-INVOICE-11]")
	})

	t.Run("deductions in credit notes", func(t *testing.T) {
		inv := deductionInvoice()
		inv.Type = bill.InvoiceTypeCreditNote
		inv.Series = "NC SERIES-A"
		inv.Preceding = inv.Preceding[:1]
		inv.Preceding[0].Reason = "Refund"
		inv.Discounts = inv.Discounts[:1]
		require.NoError(t, inv.Calculate())
		inv.Tax.Ext = inv.Tax.Ext.Set(addon.ExtKeyInvoiceType, addon.InvoiceTypeCreditNote)
		assert.ErrorContains(t, rules.Validate(inv), "[GOBL-PT-SAFT-BILL-INVOICE-18] discount deductions are only supported in invoices (FT, FS, FR) and pro-forma invoices (PF)")
	})

	t.Run("deductions in debit notes", func(t *testing.T) {
		inv := deductionInvoice()
		inv.Series = "ND SERIES-A"
		require.NoError(t, inv.Calculate())
		inv.Tax.Ext = inv.Tax.Ext.Set(addon.ExtKeyInvoiceType, addon.InvoiceTypeDebitNote)
		assert.ErrorContains(t, rules.Validate(inv), "[GOBL-PT-SAFT-BILL-INVOICE-18] discount deductions are only supported in invoices (FT, FS, FR) and pro-forma invoices (PF)")
	})

	t.Run("valid deductions in pro-forma invoices", func(t *testing.T) {
		inv := deductionInvoice()
		inv.Series = "PF SERIES-A"
		require.NoError(t, inv.Calculate())
		inv.Tax.Ext = inv.Tax.Ext.Delete(addon.ExtKeyInvoiceType).Set(addon.ExtKeyWorkType, addon.WorkTypeProforma)
		assert.NoError(t, rules.Validate(inv))
	})

	t.Run("deductions in consignment invoices and credit notes", func(t *testing.T) {
		for _, typ := range []cbc.Code{addon.WorkTypeConsignmentInv, addon.WorkTypeConsignmentCredit} {
			inv := deductionInvoice()
			inv.Series = cbc.Code(typ.String() + " SERIES-A")
			require.NoError(t, inv.Calculate())
			inv.Tax.Ext = inv.Tax.Ext.Delete(addon.ExtKeyInvoiceType).Set(addon.ExtKeyWorkType, typ)
			assert.ErrorContains(t, rules.Validate(inv), "[GOBL-PT-SAFT-BILL-INVOICE-18] discount deductions are only supported in invoices (FT, FS, FR) and pro-forma invoices (PF)", typ)
		}
	})

	t.Run("missing reference with several preceding documents", func(t *testing.T) {
		inv := deductionInvoice()
		inv.Discounts[1].Ext = tax.Extensions{}
		require.NoError(t, inv.Calculate())
		assert.ErrorContains(t, rules.Validate(inv), "[GOBL-PT-SAFT-BILL-DISCOUNT-04] ($.discounts[1].ext) discount deductions require 'pt-saft-reference' extension")
	})

	t.Run("missing reference with a single preceding document is normalized", func(t *testing.T) {
		inv := deductionInvoice()
		inv.Preceding = inv.Preceding[:1]
		inv.Discounts = inv.Discounts[:1]
		inv.Discounts[0].Ext = tax.Extensions{}
		require.NoError(t, inv.Calculate())
		assert.NoError(t, rules.Validate(inv))
	})

	t.Run("reference not in preceding documents", func(t *testing.T) {
		inv := deductionInvoice()
		inv.Discounts[1] = deduction(2000, "FT SERIES-A/3")
		require.NoError(t, inv.Calculate())
		assert.ErrorContains(t, rules.Validate(inv), "[GOBL-PT-SAFT-BILL-INVOICE-21] discount deduction 'pt-saft-reference' must match a preceding document")
	})

	t.Run("reference to a document that is not an invoice", func(t *testing.T) {
		inv := deductionInvoice()
		inv.Preceding[1] = &org.DocumentRef{Series: "GT SERIES-A", Code: "1"}
		inv.Discounts[1] = deduction(2000, "GT SERIES-A/1")
		require.NoError(t, inv.Calculate())
		assert.ErrorContains(t, rules.Validate(inv), "[GOBL-PT-SAFT-BILL-DISCOUNT-03] ($.discounts[1].ext) discount deduction preceding document must be an invoice (FT, FS, FR)")
	})

	t.Run("deduction without preceding documents", func(t *testing.T) {
		inv := validInvoice()
		inv.Discounts = []*bill.Discount{deduction(1000, "")}
		require.NoError(t, inv.Calculate())
		assert.ErrorContains(t, rules.Validate(inv), "[GOBL-PT-SAFT-BILL-INVOICE-20] ($.preceding) discount deductions require a preceding document")
	})

	t.Run("deduction without VAT", func(t *testing.T) {
		inv := deductionInvoice()
		inv.Discounts[0].Taxes = nil
		require.NoError(t, inv.Calculate())
		assert.ErrorContains(t, rules.Validate(inv), "[GOBL-PT-SAFT-BILL-DISCOUNT-01] ($.discounts[0].taxes) discount deduction taxes must include VAT category")
	})

	t.Run("deduction with zero amount", func(t *testing.T) {
		inv := deductionInvoice()
		inv.Discounts[0].Amount = num.MakeAmount(0, 2)
		require.NoError(t, inv.Calculate())
		assert.ErrorContains(t, rules.Validate(inv), "[GOBL-PT-SAFT-BILL-DISCOUNT-02] ($.discounts[0].amount) discount deduction amount must be greater than 0")
	})
}

// ratedLine returns a line for the given price in cents taxed at the given VAT rate.
func ratedLine(cents int64, rate cbc.Key) *bill.Line {
	return &bill.Line{
		Quantity: num.MakeAmount(1, 0),
		Item:     &org.Item{Name: "Test Item", Price: num.NewAmount(cents, 2)},
		Taxes:    tax.Set{ratedVAT(rate)},
	}
}

// ratedDeduction returns an advance payment deduction for the given amount in cents
// taxed at the given VAT rate.
func ratedDeduction(cents int64, rate cbc.Key) *bill.Discount {
	d := deduction(cents, "")
	d.Taxes = tax.Set{ratedVAT(rate)}
	return d
}

func ratedVAT(rate cbc.Key) *tax.Combo {
	c := &tax.Combo{Category: tax.CategoryVAT, Rate: rate}
	if rate == "exempt" {
		c.Ext = tax.ExtensionsOf(cbc.CodeMap{"pt-exemption-code": "M07"})
	}
	return c
}

// ratedDeductionDocs returns an invoice (FT), a pro-forma invoice (PF) and an order (OU)
// with the given lines and deductions, the latter on a single preceding document. The
// pro-forma gets its work type in calculateInvoice.
func ratedDeductionDocs(lines []*bill.Line, discounts []*bill.Discount) (ft, pf *bill.Invoice, ou *bill.Order) {
	preceding := []*org.DocumentRef{{Series: "FT SERIES-A", Code: "1", IssueDate: cal.NewDate(2022, 12, 1)}}

	ft = validInvoice()
	ft.Lines, ft.Discounts, ft.Preceding = lines, discounts, preceding

	pf = validInvoice()
	pf.Series = "PF SERIES-A"
	pf.Lines, pf.Discounts, pf.Preceding = lines, discounts, preceding

	ou = deductionOrder(addon.WorkTypeOther)
	ou.Lines, ou.Discounts, ou.Preceding = lines, discounts, preceding

	return ft, pf, ou
}

func TestDeductionTotalsValidation(t *testing.T) {
	const (
		invoicePayable = "[GOBL-PT-SAFT-BILL-INVOICE-09] ($.totals.payable) must be no less than 0"
		invoiceRates   = "[GOBL-PT-SAFT-BILL-INVOICE-22] ($.totals.taxes) discount deductions must not exceed the lines taxed at the same rate"
		orderPayable   = "[GOBL-PT-SAFT-BILL-ORDER-14] ($.totals.payable) must be no less than 0"
		orderRates     = "[GOBL-PT-SAFT-BILL-ORDER-15] ($.totals.taxes) discount deductions must not exceed the lines taxed at the same rate"
	)

	tests := []struct {
		name      string
		lines     func() []*bill.Line
		discounts func() []*bill.Discount
		total     string // expected total without taxes
		payable   string // expected payable total
		invoice   []string
		order     []string
	}{
		{
			name:      "deduction over the grand total",
			lines:     func() []*bill.Line { return []*bill.Line{ratedLine(10000, "reduced")} },
			discounts: func() []*bill.Discount { return []*bill.Discount{ratedDeduction(9000, "general")} },
			total:     "10.00",
			payable:   "-4.70",
			invoice:   []string{invoicePayable, invoiceRates},
			order:     []string{orderPayable, orderRates},
		},
		{
			name:      "deduction at a rate without lines",
			lines:     func() []*bill.Line { return []*bill.Line{ratedLine(10000, "reduced")} },
			discounts: func() []*bill.Discount { return []*bill.Discount{ratedDeduction(3000, "general")} },
			total:     "70.00",
			payable:   "69.10",
			invoice:   []string{invoiceRates},
			order:     []string{orderRates},
		},
		{
			name: "deduction over the lines at its rate",
			lines: func() []*bill.Line {
				return []*bill.Line{ratedLine(5000, "general"), ratedLine(20000, "reduced")}
			},
			discounts: func() []*bill.Discount { return []*bill.Discount{ratedDeduction(10000, "general")} },
			total:     "150.00",
			payable:   "150.50",
			invoice:   []string{invoiceRates},
			order:     []string{orderRates},
		},
		{
			name:      "exempt deduction with taxed lines only",
			lines:     func() []*bill.Line { return []*bill.Line{ratedLine(10000, "general")} },
			discounts: func() []*bill.Discount { return []*bill.Discount{ratedDeduction(3000, "exempt")} },
			total:     "70.00",
			payable:   "93.00",
			invoice:   []string{invoiceRates},
			order:     []string{orderRates},
		},
		{
			name: "deduction within the lines at its rate",
			lines: func() []*bill.Line {
				return []*bill.Line{ratedLine(5000, "general"), ratedLine(20000, "reduced")}
			},
			discounts: func() []*bill.Discount { return []*bill.Discount{ratedDeduction(4000, "general")} },
			total:     "210.00",
			payable:   "224.30",
		},
		{
			name: "deductions for all the lines at their rates",
			lines: func() []*bill.Line {
				return []*bill.Line{ratedLine(5000, "general"), ratedLine(20000, "exempt")}
			},
			discounts: func() []*bill.Discount {
				return []*bill.Discount{ratedDeduction(5000, "general"), ratedDeduction(20000, "exempt")}
			},
			total:   "0.00",
			payable: "0.00",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ft, pf, ou := ratedDeductionDocs(tt.lines(), tt.discounts())

			for _, inv := range []*bill.Invoice{ft, pf} {
				calculateInvoice(t, inv)
				assert.Equal(t, tt.total, inv.Totals.Total.String(), inv.Series)
				assert.Equal(t, tt.payable, inv.Totals.Payable.String(), inv.Series)
				assertRuleErrors(t, rules.Validate(inv), tt.invoice, inv.Series)
			}

			require.NoError(t, ou.Calculate())
			assert.Equal(t, tt.total, ou.Totals.Total.String())
			assert.Equal(t, tt.payable, ou.Totals.Payable.String())
			assertRuleErrors(t, rules.Validate(ou), tt.order, ou.Series)
		})
	}

	t.Run("negative rate totals without deductions", func(t *testing.T) {
		// Documents without deductions are not affected by the deduction checks
		lines := []*bill.Line{ratedLine(5000, "general"), ratedLine(20000, "reduced")}
		discounts := []*bill.Discount{ratedDeduction(10000, "general")}
		discounts[0].Key = cbc.KeyEmpty
		ft, pf, ou := ratedDeductionDocs(lines, discounts)

		for _, inv := range []*bill.Invoice{ft, pf} {
			calculateInvoice(t, inv)
			assert.NoError(t, rules.Validate(inv), inv.Series)
		}

		require.NoError(t, ou.Calculate())
		assert.NoError(t, rules.Validate(ou))
	})
}

// calculateInvoice calculates the invoice and, as the invoice type is set by the
// calculation, replaces it with the pro-forma work type in documents of a PF series.
func calculateInvoice(t *testing.T, inv *bill.Invoice) {
	t.Helper()
	require.NoError(t, inv.Calculate(), inv.Series)
	if inv.Series == "PF SERIES-A" {
		inv.Tax.Ext = inv.Tax.Ext.Delete(addon.ExtKeyInvoiceType).Set(addon.ExtKeyWorkType, addon.WorkTypeProforma)
	}
}

// assertRuleErrors checks that the validation error contains every expected message,
// or that there is no error when none is expected.
func assertRuleErrors(t *testing.T, err error, expected []string, msgAndArgs ...any) {
	t.Helper()
	if len(expected) == 0 {
		assert.NoError(t, err, msgAndArgs...)
		return
	}
	for _, exp := range expected {
		assert.ErrorContains(t, err, exp, msgAndArgs...)
	}
}
