package api

// sampleInvoice is an FA(3) invoice reduced to the fields a send reads.
const sampleInvoice = `<?xml version="1.0" encoding="UTF-8"?>
<Faktura xmlns="http://crd.gov.pl/wzor/2025/06/25/13775/">
  <Naglowek>
    <KodFormularza kodSystemowy="FA (3)" wersjaSchemy="1-0E">FA</KodFormularza>
  </Naglowek>
  <Podmiot1><DaneIdentyfikacyjne><NIP>1234567890</NIP></DaneIdentyfikacyjne></Podmiot1>
  <Podmiot2><DaneIdentyfikacyjne><NIP>9999999999</NIP></DaneIdentyfikacyjne></Podmiot2>
  <Fa><P_1>2026-02-01</P_1></Fa>
</Faktura>
`

// sampleForm is the form sampleInvoice declares.
func sampleForm() FormCode {
	return FormCode{SystemCode: "FA (3)", SchemaVersion: "1-0E", Value: "FA"}
}
