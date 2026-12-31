package privacy

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAllowListKeepsWhatAPaymentNeeds(t *testing.T) {
	for in, want := range map[string]string{
		"Sent Rs.3379.00\nFrom HDFC Bank A/C *8936\nTo BOOK WORLD\nOn 25/12/26\nRef 743091621322\nNot You?": "Sent Rs.3379.00\nFrom [name 1] Bank A/C *8936\nTo [name 2]\nOn 25/12/26\nRef [number 3]\nNot You?",
		"INR 1,250.00 spent on card XX4321 at Cafe One on 24-Dec-2026 at 19:12:02.":                         "INR 1,250.00 spent on card XX4321 at [name 1] on 24-Dec-2026 at 19:12:02.",
		"OTP is 482913 for txn of ₹277":                "OTP is [number 1] for txn of ₹277",
		"debited to asha.k@okbank, asha.k@okbank":      "debited to [name 1]",
		"Account Number XXXXXXXXXX4567 towards":        "Account Number XXXXXXXXXX4567 towards",
		"Card ending in 4432 due 03 Jan 2027":          "Card ending in 4432 due 03 Jan 2027",
		"due on 28/12/2026. Paid 2026-12-24:19:12:02.": "due on 28/12/2026. Paid 2026-12-24:19:12:02.",
		"a. Date: 21-12-26 b. Sender: Asha":            "a. Date: 21-12-26 [name 1] Sender: [name 2]",
		"":                                             "",
	} {
		require.Equal(t, want, AllowList(in))
	}
}

// Every made-up address, however it is written and wherever it stands, has to
// go completely.
func TestAllowListLeavesOutAddresses(t *testing.T) {
	addresses := []string{
		"Flat No 702, Neel Kunj, Tulip Society Road, Baner, Pune, Maharashtra 411999",
		"12-3-26/A Lake View, Hyderabad - 500999", "8-2-26 Rose Villa", "H.No. 4/12/27, Sector 9, Noida 201999",
		"100,Village Kheda,-link Rod\nDehradun,,Uttarakhand ,248999,", "B-404,GreenPark.Mumbai.400999",
		"221B MG Road, 2nd Floor, Block C, New Delhi-110999", "Plot 2026 Main Street 560999", "4432 Station Road",
		"फ्लैट ७०२, बाणेर, पुणे ४११९९९", "Kunj-May-Nagar/Apartment#12:30", "Shanti\u200bNiwas 12\u00a0Cross", "neel_kunj@tulip", "https://maps.example/Tulip/Kunj?411999",
		"Rs Nagar 411999", "Tower XX4321", "Dr. O’Neil Lane", "Ｆｌａｔ ７０２ Baner",
	}
	around := []string{"%s", "Dear customer, order delivered to %s. Total Rs. 450.00", "Rs 450 paid%sOTP", "Bill to:%s\nDue date 03/01/2027",
		"card %s", "account %s 450 INR", "on %s", "Date: 03/01/2027 %s", "(%s)", "%s Rs 450", "Rs 450 %s"}
	// What may be left once the blanks go: the words around the address, and
	// the listed values.
	blank := regexp.MustCompile(`\[(?:name|number) \d+\]`)
	left := regexp.MustCompile(`[\pL\pN]+`)
	fine := map[string]bool{}
	for _, w := range strings.Fields("dear customer order delivered to total rs 450 00 paid otp bill due date 03 01 2027 card account inr on may") {
		fine[w] = true
	}
	for _, address := range addresses {
		for _, frame := range around {
			for _, text := range []string{address, strings.ToUpper(address), strings.ToLower(address), strings.ReplaceAll(address, " ", "\n")} {
				got := AllowList(strings.Replace(frame, "%s", text, 1))
				for _, w := range left.FindAllString(blank.ReplaceAllString(got, " "), -1) {
					if !fine[strings.ToLower(w)] {
						t.Errorf("%q left %q in %q", text, w, got)
					}
				}
			}
		}
	}
}

func TestSafeWordsHaveNoAddressWords(t *testing.T) {
	for _, w := range strings.Fields(`road street lane flat floor house block sector plot tower building society apartment
		nagar colony village town city district state pin pincode near opposite opp behind main new old north south east west
		cross park garden market station office home india delhi mumbai pune`) {
		if w == "pin" { // a card's PIN; the pincode after it is a number
			continue
		}
		require.False(t, safeWords[w], w)
	}
}

func TestAllowListNeverRestoresCredentials(t *testing.T) {
	safe, blanks := AllowListBlanks("Rs. 500 spent on A/c 1234. Never share OTP. Use this OTP to verify your account 7391. OTP for Rs. 500 due is 482913")
	require.Contains(t, safe, "A/c 1234")
	require.Contains(t, safe, "Rs. 500")
	for _, secret := range []string{"482913", "7391"} {
		require.NotContains(t, safe, secret)
		for _, left := range blanks {
			require.NotContains(t, left, secret)
		}
	}
}

// Without these a failed build reads just like a failed payment.
func TestAllowListKeepsWhatASoftwareAlertIsAbout(t *testing.T) {
	got := AllowList("Subject: [asha/kitchen-app] PR run failed: Validate - Tidy the Home page (869072d)\n\nValidate workflow run\nSome jobs were not successful\nFailed in 13 minutes and 52 seconds")
	for _, want := range []string{"run failed: Validate", "Validate workflow run", "Some jobs were not successful", "minutes and"} {
		require.Contains(t, got, want)
	}
	for _, hidden := range []string{"asha", "kitchen", "869072d"} {
		require.NotContains(t, got, hidden)
	}
}
