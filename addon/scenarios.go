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
			Filter: isUntypedInvoice,
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyInvoiceType: InvoiceTypeStandard,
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
		// Placed after the FR scenario so it wins when both match: an FS is a very
		// special document and is never turned into another type.
		{
			Types: []cbc.Key{bill.InvoiceTypeStandard},
			Tags:  []cbc.Key{tax.TagSimplified},
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyInvoiceType: InvoiceTypeSimplified,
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

func isUntypedInvoice(doc any) bool {
	inv, ok := doc.(*bill.Invoice)
	if !ok {
		return false
	}

	return isUntyped(inv)
}

func isInvoiceReceiptCandidate(doc any) bool {
	inv, ok := doc.(*bill.Invoice)
	if !ok {
		return false
	}

	// An explicit type is respected.
	if !isUntyped(inv) {
		return false
	}

	return inv.HasTags(pt.TagInvoiceReceipt) || inv.Totals.Paid()
}

func isUntyped(inv *bill.Invoice) bool {
	return invoiceTaxExt(inv).Get(ExtKeyInvoiceType) == cbc.CodeEmpty
}
