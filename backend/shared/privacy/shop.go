package privacy

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// businessWords mark a name as a business, not a person.
var businessWords = func() map[string]bool {
	words := map[string]bool{}
	for _, w := range strings.Fields(`PVT PRIVATE LTD LIMITED LLP INC CORP CORPORATION COMPANY CO SERVICES SERVICE
		SOLUTIONS TECHNOLOGIES TECHNOLOGY TECH STORE STORES MART SHOP SHOPPE ENTERPRISES ENTERPRISE TRADERS TRADING
		AGENCY AGENCIES FOODS FOOD RESTAURANT CAFE HOTEL HOTELS MEDICAL MEDICALS PHARMA PHARMACY CHEMIST CHEMISTS
		HOSPITAL CLINIC BAKERY BAKERS SWEETS GENERAL KIRANA SUPERMARKET PETROL FUEL FUELS MOTORS AUTOMOBILES CENTRE
		CENTER INDIA INTERNATIONAL GLOBAL RETAIL PAYMENTS PAYMENT BANK INSURANCE FINANCE MERCHANT QR STATION
		COLLECTION FASHION ELECTRONICS MOBILES TRAVELS TOURS LOGISTICS VENTURES INDUSTRIES DAIRY FRUITS VEGETABLES`) {
		words[w] = true
	}
	return words
}()

var (
	// merchantVPA marks a VPA a payment company issued to a business.
	merchantVPA = regexp.MustCompile(`(?i)(paytmqr|bharatpe|razorpay|payu|cashfree|pinelabs|ezetap|mswipe|merchant|^gpay-|\.rzp|billdesk)`)
	// personalVPA is a phone number, or a PhonePe or Google Pay handle people
	// get for themselves.
	personalVPA = regexp.MustCompile(`(?i)^(\d{10}|q\d{6,}|[a-z][a-z0-9._-]*)@(ybl|ibl|axl|okaxis|oksbi|okhdfcbank|okicici|paytm|apl|yapl|upi|ptyes|ptaxis|pthdfc|ptsbi|naviaxis|fam|jupiteraxis|slice|superyes)$`)
	nameWord    = regexp.MustCompile(`^[A-Z]+\.?$`)
)

var (
	// addressWords make a name read like part of an address.
	addressWords = strings.Fields(`flat floor house plot block sector tower wing building bldg road rd street st lane marg nagar
		society soc apartment apartments apt residency residence villa villas vihar enclave colony chawl village layout phase
		near opp opposite behind district taluka tehsil pin pincode kunj niwas bhavan bhawan heights towers homes complex`)
	// shopWords make a name a shop's, on top of LooksLikePerson's own list.
	shopWords = strings.Fields(`world book books corner point hub zone palace studio salon spa gym digital super fresh farm farms
		kitchen dhaba juice tea coffee pizza burger biryani parlour laundry electricals hardware furniture optical optics
		jewellers toys sports cycles tyres garage auto dairy meat chicken fish vegetable fruit provision provisions daily needs
		mutual fund funds finserv securities broking airlines airways electricity telecom broadband`)

	// brandWords are chains and services everyone uses. Keep words out that
	// are also people's names, such as Zara.
	brandWords = strings.Fields(`swiggy zomato zepto blinkit bigbasket instamart dunzo amazon flipkart myntra meesho ajio nykaa ikea
		uber ola rapido irctc makemytrip goibibo redbus cleartrip airbnb indigo spicejet netflix hotstar spotify youtube google
		apple microsoft adobe openai anthropic github steam playstation airtel jio vodafone bsnl tata adani reliance dmart starbucks
		mcdonalds mcdonald's kfc dominos domino's subway haldirams decathlon croma cultfit cult apollo pharmeasy netmeds
		practo paytm phonepe razorpay cred zerodha groww bookmyshow pvr inox lenskart urbancompany fedex dhl bluedart delhivery`)
)

// AddressWord reports whether a lowercase word reads like part of an address.
func AddressWord(word string) bool { return slices.Contains(addressWords, word) }

// ShopWord reports whether a lowercase word makes a name a shop's.
func ShopWord(word string) bool { return slices.Contains(shopWords, word) }

// SurelyShop reports whether a saved payee's name is a shop's and not a
// person's or a place's. When unsure it says no: a single word could be a
// first name, so one counts only when it is a known word or brand.
func SurelyShop(name string) bool {
	words := strings.FieldsFunc(strings.ToLower(name), func(c rune) bool {
		return !unicode.IsLetter(c) && !unicode.IsMark(c) && c != '\''
	})
	if len(words) == 0 || len(words) > 5 || len(name) > 40 || strings.ContainsFunc(name, unicode.IsDigit) || strings.ContainsAny(name, "@,\n") {
		return false
	}
	known := false
	for _, w := range words {
		if AddressWord(w) {
			return false
		}
		known = known || ShopWord(w) || businessWords[strings.ToUpper(w)] || slices.Contains(brandWords, w)
	}
	return known
}

// LooksLikePerson reports whether a UPI payment went to a person rather than
// a business, from the name the bank gave and the VPA. Drivers, vendors with
// their own QR and friends all count. Unsure is no.
func LooksLikePerson(merchant, vpa string) bool {
	merchant = strings.TrimSpace(merchant)
	if strings.Contains(merchant, "@") {
		// A UPI source keeps its VPA as the merchant.
		vpa, merchant = merchant, ""
	}
	vpa = strings.TrimSpace(vpa)
	if vpa != "" {
		if merchantVPA.MatchString(vpa) {
			return false
		}
		if merchant == "" {
			return personalVPA.MatchString(vpa)
		}
	}
	words := strings.Fields(strings.ToUpper(merchant))
	if len(words) == 0 || len(words) > 4 {
		return false
	}
	for _, w := range words {
		if !nameWord.MatchString(w) || businessWords[strings.TrimSuffix(w, ".")] {
			return false
		}
	}
	return true
}
