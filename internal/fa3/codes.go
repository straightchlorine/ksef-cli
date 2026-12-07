package fa3

import (
	"slices"
	"strings"
)

// countryCodes is the schema's TKodKraju: what a KodKraju may hold. Greece is GR
// here, though its VAT prefix is EL.
const countryCodes = "AF AX AL DZ AD AO AI AQ AG AN SA AR AM AW AU AT AZ BS BH BD BB " +
	"BE BZ BJ BM BT BY BO BQ BA BW BR BN IO BG BF BI XC CL CN HR CW " +
	"CY TD ME DK DM DO DJ EG EC ER EE ET FK FJ PH FI FR TF GA GM GH " +
	"GI GR GD GL GE GU GG GY GF GP GT GN GQ GW HT ES HN HK IN ID IQ " +
	"IR IE IS IL JM JP YE JE JO KY KH CM CA QA KZ KE KG KI CO KM CG " +
	"CD KP XK CR CU KW LA LS LB LR LY LI LT LV LU MK MG YT MO MW MV " +
	"MY ML MT MP MA MQ MR MU MX XL FM UM MD MC MN MS MZ MM NA NR NP " +
	"NL DE NE NG NI NU NF NO NC NZ PS OM PK PW PA PG PY PE PN PF PL " +
	"GS PT PR CF CZ KR ZA RE RU RO RW EH BL KN LC MF VC SV WS AS SM " +
	"SN RS SC SL SG SK SI SO LK PM US SZ SD SS SR SJ SH SY CH SE TJ " +
	"TH TW TZ TG TK TO TT TN TR TM TV UG UA UY UZ VU WF VA HU VE GB " +
	"VN IT TL CI BV CX IM SX CK VI VG HM CC MH FO SB ST TC ZM CV ZW " +
	"AE XI"

// currencyCodes is the schema's TKodWaluty: what a KodWaluty may hold.
const currencyCodes = "AED AFN ALL AMD ANG AOA ARS AUD AWG AZN BAM BBD BDT BGN BHD BIF " +
	"BMD BND BOB BOV BRL BSD BTN BWP BYN BZD CAD CDF CHE CHF CHW CLF " +
	"CLP CNY COP COU CRC CUC CUP CVE CZK DJF DKK DOP DZD EGP ERN ETB " +
	"EUR FJD FKP GBP GEL GGP GHS GIP GMD GNF GTQ GYD HKD HNL HRK HTG " +
	"HUF IDR ILS IMP INR IQD IRR ISK JEP JMD JOD JPY KES KGS KHR KMF " +
	"KPW KRW KWD KYD KZT LAK LBP LKR LRD LSL LYD MAD MDL MGA MKD MMK " +
	"MNT MOP MRU MUR MVR MWK MXN MXV MYR MZN NAD NGN NIO NOK NPR NZD " +
	"OMR PAB PEN PGK PHP PKR PLN PYG QAR RON RSD RUB RWF SAR SBD SCR " +
	"SDG SEK SGD SHP SLL SOS SRD SSP STN SVC SYP SZL THB TJS TMT TND " +
	"TOP TRY TTD TWD TZS UAH UGX USD USN UYI UYU UYW UZS VES VND VUV " +
	"WST XAF XAG XAU XBA XBB XBC XBD XCD XCG XDR XOF XPD XPF XPT XSU " +
	"XUA XXX YER ZAR ZMW ZWL"

// codeSet is the set of the space-separated codes in list.
func codeSet(list string) map[string]bool {
	set := map[string]bool{}
	for _, code := range strings.Fields(list) {
		set[code] = true
	}

	return set
}

var (
	countrySet  = codeSet(countryCodes)
	currencySet = codeSet(currencyCodes)
)

func isCountry(code string) bool { return countrySet[code] }

// IsCurrency says whether code is a currency FA(3) takes.
func IsCurrency(code string) bool { return currencySet[code] }

// countryNames maps English and Polish names to codes, for a free-text country
// field. Keys are upper case.
var countryNames = map[string]string{
	"AUSTRIA": "AT", "BELGIUM": "BE", "BELGIA": "BE", "BULGARIA": "BG", "BUŁGARIA": "BG",
	"CROATIA": "HR", "CHORWACJA": "HR", "CYPRUS": "CY", "CYPR": "CY", "CZECHIA": "CZ",
	"CZECH REPUBLIC": "CZ", "CZECHY": "CZ", "DENMARK": "DK", "DANIA": "DK", "ESTONIA": "EE",
	"FINLAND": "FI", "FINLANDIA": "FI", "FRANCE": "FR", "FRANCJA": "FR", "GERMANY": "DE",
	"NIEMCY": "DE", "GREECE": "GR", "GRECJA": "GR", "HUNGARY": "HU", "WĘGRY": "HU",
	"IRELAND": "IE", "IRLANDIA": "IE", "ITALY": "IT", "WŁOCHY": "IT", "LATVIA": "LV",
	"ŁOTWA": "LV", "LITHUANIA": "LT", "LITWA": "LT", "LUXEMBOURG": "LU", "LUKSEMBURG": "LU",
	"MALTA": "MT", "NETHERLANDS": "NL", "HOLANDIA": "NL", "NIDERLANDY": "NL", "POLAND": "PL",
	"POLSKA": "PL", "PORTUGAL": "PT", "PORTUGALIA": "PT", "ROMANIA": "RO", "RUMUNIA": "RO",
	"SLOVAKIA": "SK", "SŁOWACJA": "SK", "SLOVENIA": "SI", "SŁOWENIA": "SI", "SPAIN": "ES",
	"HISZPANIA": "ES", "SWEDEN": "SE", "SZWECJA": "SE", "UNITED KINGDOM": "GB",
	"WIELKA BRYTANIA": "GB", "UNITED STATES": "US", "USA": "US", "STANY ZJEDNOCZONE": "US",
	"SWITZERLAND": "CH", "SZWAJCARIA": "CH", "NORWAY": "NO", "NORWEGIA": "NO",
	"UKRAINE": "UA", "UKRAINA": "UA",
}

// CountryCode takes a country code or a known English or Polish country name,
// in any case, and returns the code. ok is false when it is neither. EL, the VAT
// prefix of Greece, gives GR.
func CountryCode(s string) (code string, ok bool) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if code, ok := countryNames[s]; ok {
		return code, true
	}
	if s == "EL" {
		return "GR", true // EL is the VAT prefix of Greece, not its country code
	}
	if isCountry(s) {
		return s, true
	}

	return "", false
}

// euVATPrefixList is the country prefixes FA(3) takes for an EU VAT number.
const euVATPrefixList = "AT BE BG CY CZ DE DK EE EL ES FI FR HR HU IE IT LT LU LV MT NL PL " +
	"PT RO SE SI SK XI"

var euVATPrefixes = codeSet(euVATPrefixList)

// paymentForms are the FA(3) codes of FormaPlatnosci, by the names the tool
// gives them.
var paymentForms = []struct{ name, code string }{
	{"cash", "1"}, {"card", "2"}, {"voucher", "3"}, {"cheque", "4"}, {"credit", "5"},
	{"transfer", "6"}, {"mobile", "7"},
}

// PaymentCode is the FormaPlatnosci code of a payment form by name, such as
// "transfer", and says whether the name is one.
func PaymentCode(name string) (code string, ok bool) {
	for _, f := range paymentForms {
		if f.name == name {
			return f.code, true
		}
	}

	return "", false
}

// PaymentName is the name of the payment form a FormaPlatnosci code stands
// for, and says whether the code is one.
func PaymentName(code string) (name string, ok bool) {
	for _, f := range paymentForms {
		if f.code == code {
			return f.name, true
		}
	}

	return "", false
}

// PaymentNames are the names of the payment forms, in alphabetical order.
func PaymentNames() []string {
	names := make([]string, len(paymentForms))
	for i, f := range paymentForms {
		names[i] = f.name
	}
	slices.Sort(names)

	return names
}
