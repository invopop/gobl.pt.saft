package addon

import (
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/regimes/pt"
	"github.com/invopop/gobl/tax"
)

var scenarios = []*tax.ScenarioSet{
	invoiceScenarios,
}

var invoiceScenarios = &tax.ScenarioSet{
	Schema: bill.ShortSchemaInvoice,
	List: []*tax.Scenario{
		{
			Types:  []cbc.Key{bill.InvoiceTypeStandard},
			Filter: isStandardInvoiceCandidate,
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyInvoiceType: InvoiceTypeStandard,
			}),
		},
		{
			Types: []cbc.Key{bill.InvoiceTypeStandard},
			Tags:  []cbc.Key{tax.TagSimplified},
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyInvoiceType: InvoiceTypeSimplified,
			}),
		},
		{
			Types: []cbc.Key{bill.InvoiceTypeStandard},
			Tags:  []cbc.Key{TagCashVAT},
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyCashVAT: "1",
			}),
		},
		{
			Types:  []cbc.Key{bill.InvoiceTypeStandard},
			Filter: isInvoiceReceiptCandidate,
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyInvoiceType: InvoiceTypeInvoiceReceipt,
			}),
		},
		{
			Types: []cbc.Key{bill.InvoiceTypeDebitNote},
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyInvoiceType: InvoiceTypeDebitNote,
			}),
		},
		{
			Types: []cbc.Key{bill.InvoiceTypeCreditNote},
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyInvoiceType: InvoiceTypeCreditNote,
			}),
		},
		{
			Types: []cbc.Key{bill.InvoiceTypeProforma},
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyWorkType: WorkTypeProforma,
			}),
		},
	},
}

func isStandardInvoiceCandidate(doc any) bool {
	inv, ok := doc.(*bill.Invoice)
	if !ok {
		return false
	}

	return !invoiceTypeExt(inv).In(InvoiceTypeSimplified, InvoiceTypeInvoiceReceipt)
}

func isInvoiceReceiptCandidate(doc any) bool {
	inv, ok := doc.(*bill.Invoice)
	if !ok {
		return false
	}

	// FS is a very special document, so it is never turned into an FR.
	if isSimplifiedInvoice(inv) {
		return false
	}

	if inv.HasTags(pt.TagInvoiceReceipt) {
		return true
	}

	// Issuing an FR when fully paid in advance is optional, so an explicit type
	// is respected (e.g. an FT followed by an RC receipt), while an FR set on a
	// previous pass keeps matching so it survives recalculation.
	return isUntypedOrInvoiceReceipt(inv) && inv.Totals.Paid()
}

func invoiceTypeExt(inv *bill.Invoice) cbc.Code {
	return invoiceTaxExt(inv).Get(ExtKeyInvoiceType)
}

func isSimplifiedInvoice(inv *bill.Invoice) bool {
	return inv.HasTags(tax.TagSimplified) || invoiceTypeExt(inv) == InvoiceTypeSimplified
}

func isUntypedOrInvoiceReceipt(inv *bill.Invoice) bool {
	return invoiceTypeExt(inv).In(cbc.CodeEmpty, InvoiceTypeInvoiceReceipt)
}
