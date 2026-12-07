package fa3

import (
	"strings"
	"time"
)

var testNow = time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)

// foreignInvoice is built by hand: euros at a rate, an EU buyer, an account
// with SWIFT, and the optional blocks.
func foreignInvoice() *Invoice {
	return &Invoice{
		Number: "FV/1", Currency: "eur", Issued: "2026-03-01", Rate: "4.25",
		PlaceOfIssue: "Kraków", OrderNumber: "PO-7",
		Seller: Party{Name: "Jan", Addr1: "Prosta 1", Addr2: "00-001 Warszawa", NIP: "123-456-32-18"},
		Buyer: Party{Name: "Kupiec & Co", Addr1: "Str. 1", Addr2: "Berlin", VAT: "de 123",
			Country: "Niemcy"},
		Lines: []Line{{Name: "Usługa", Unit: "godz.", Quantity: 1.5, UnitPrice: 100},
			// 0.1+0.2 is 0.30000000000000004 as a float, and 33.3333 is a price finer than a grosz
			{Name: "Drobne", Quantity: 0.1 + 0.2, UnitPrice: 33.3333}},
		Account: "PL61109010140000071219812874", SWIFT: "WBKPPLPP",
		Extras: []Extra{{Key: "Uwagi", Value: Text(strings.Repeat("ż", 300))}},
	}
}

// vatInvoice is a PLN invoice with 23% VAT on two items: 20 kWh at 0.90 and one
// piece at 25.60, net 43.60, and a declared total that is not rounded.
func vatInvoice() *Invoice {
	return &Invoice{
		Number: "FV/1", Currency: "PLN", Issued: "2026-03-01", VATRate: 23,
		Seller: Party{Name: "S", Addr1: "A 1", NIP: "1234563218"},
		Buyer:  Party{Name: "B", Addr1: "B 2", NIP: "9999999999"},
		Lines: []Line{{Name: "Energia", Unit: "kWh", Quantity: 20, UnitPrice: 0.90},
			{Name: "Dystrybucja", Quantity: 1, UnitPrice: 25.60}},
		DeclaredTotal: 53.628, // unrounded, as Invoify may carry it
	}
}

// exemptInvoice is a PLN invoice without VAT, for a Polish buyer.
func exemptInvoice() *Invoice {
	return &Invoice{
		Number: "FV/2", Currency: "PLN", Issued: "2026-03-01",
		Seller: Party{Name: "S", Addr1: "A 1", NIP: "1234563218"},
		Buyer:  Party{Name: "B", Addr1: "B 2", NIP: "9999999999"},
		Lines:  []Line{{Name: "Usługa", Quantity: 1, UnitPrice: 100}},
	}
}

// euServiceInvoice is a service in euros to a buyer with a German VAT number.
func euServiceInvoice() *Invoice {
	inv := foreignInvoice()
	inv.EUService = true

	return inv
}
