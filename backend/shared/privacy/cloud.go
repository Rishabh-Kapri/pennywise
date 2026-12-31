package privacy

import (
	"context"
	"regexp"
	"slices"
	"strings"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// A model set to redacted, as every cloud model is, gets a bank message only
// after AllowListBlanks rebuilt it. A cloud model never gets a statement. Whoever rebuilds one says so with WithRebuilt; the clients
// built in internal/resolver refuse every other call about messages. So a new
// caller that forgets fails instead of leaking. The one way past this is
// UserLLMModel.ShownAll, which the owner chooses for a single try.

type rebuiltKey struct{}

// WithRebuilt marks calls whose text was made from an allow list.
func WithRebuilt(ctx context.Context) context.Context {
	return context.WithValue(ctx, rebuiltKey{}, true)
}

// Rebuilt reports whether WithRebuilt marked ctx.
func Rebuilt(ctx context.Context) bool {
	done, _ := ctx.Value(rebuiltKey{}).(bool)
	return done
}

// ErrNotRebuilt is what such a model gets for a call that would send a message
// or statement as it is.
var ErrNotRebuilt = errs.New(errs.CodeAIModelNotAllowed,
	"this holds personal details, so only a model on your own server can read it")

// ForModel starts filtering a call to m made for purpose under ctx.
func ForModel(ctx context.Context, m model.UserLLMModel, purpose model.LLMUsagePurpose) *Session {
	s := NewSession(m.Privacy, purpose)
	s.rule, s.redacts = m.PrivacyRule(s.task), m.Redacts(s.task)
	s.refused = s.redacts && !Rebuilt(ctx) || s.task == model.LLMPrivacyStatements && !m.Local() && !m.ShownAll
	s.purchases = m.PrivacyRule(model.LLMPrivacyReceipts).Mode == model.LLMPrivacyExact
	return s
}

type filterKey struct{}

// WithFilter notes on ctx how s filters the call, for whoever keeps a copy of
// what was sent.
func (s *Session) WithFilter(ctx context.Context) context.Context {
	mode := s.rule.Mode
	if s.redacts {
		mode = model.LLMPrivacyRedacted
	}
	return context.WithValue(ctx, filterKey{}, mode)
}

// FilterFrom is the mode a call's request went through, "" when it went
// through none.
func FilterFrom(ctx context.Context) model.LLMPrivacyMode {
	mode, _ := ctx.Value(filterKey{}).(model.LLMPrivacyMode)
	return mode
}

// Redacts reports whether the model gets only rebuilt text for this task.
func (s *Session) Redacts() bool { return s.redacts }

// Traced reports whether a trace may hold what this call sends and gets back.
// Traces go to another service, so only the assistant's may.
func (s *Session) Traced() bool { return s.task == model.LLMPrivacyAssistant }

// A budget's own category names and notes can say where someone lives or who
// their family is, so they have a list of their own.
var categoryWords = strings.Fields(`
	and or for of the to on in with from by as is are at not a an any all my your own use used instead here next other others
	such like including etc non no new regular recurring monthly weekly yearly annual long-term one-time small big related general misc miscellaneous
	bill bills payment payments pay fees fee charges charge dues due cost costs expense expenses spending unexpected emergency fund funds
	savings saving income salary bonus refund refunds cashback transfer transfers cash pocket money tax taxes interest principal
	loan loans emi installment installments instalments repayment repayments debt credit card cards sip mutual stock stocks bonds gold
	sovereign investment investments dividend hedge retirement insurance term life health vehicle
	home house household housing rent maintenance society renovation repair repairs furniture appliances electronics gear equipment equipments
	electricity power water gas internet broadband phone mobile recharge recharges prepaid postpaid carriers provider airtel jio vodafone idea vpn
	food groceries grocery supermarket staples snacks fruits vegetables milk dairy meat dining out eating restaurant restaurants meals drinks coffee
	tea away delivery orders order zomato swiggy zepto blinkit instamart insta mart bigbasket basket non-food non-clothing
	shopping purchase purchases items clothing clothes footwear shoes wear everyday tailoring accessories amazon flipkart apparel zara myntra outfits
	entertainment movies events music games gaming in-game video books hobbies sports outings bookmyshow steam youtube google play
	subscription subscriptions streaming netflix hotstar spotify adobe photoshop acrobat canva software apps app hosting domain design tools
	ai chatgpt todoist passport mail proton cloud storage drive one plans railway deployment homelab automation task-management pc laptop
	medical medicine medicines meds prescription doctor doctors dentist dental consultations physiotherapy visits diagnostic tests hospital
	chemist chemists pharmacy pharmacies service services optical care personal grooming haircut salon beauty gym fitness membership supplements protein
	powder muscleblaze myprotein living
	travel trip trips flight flights train trains hotel hotels cab cabs taxi bus metro parking toll tolls fuel petrol diesel car bike scooty scooter
	uber ola indigo mmt vacation holiday holidays st lt day
	family members parents relatives kids children child baby school education tuition course courses pet pets support needs given
	gift gifts birthday birthdays anniversaries anniversary wedding weddings festivals celebrations parties cakes flowers jewellery hampers
	donation donations charity prep venue deposits invitations vendor bookings named`)

var categoryWordRe = regexp.MustCompile(`[\pL\pN]+(?:-[\pL\pN]+)*|[(),.&/]`)

// SafeCategory keeps only the listed words of a category's name or notes. It is
// blank when none are.
func SafeCategory(text string) string {
	parts := strings.Split(text, " - ") // "Travel - ST" keeps its dash
	for i, part := range parts {
		kept := slices.DeleteFunc(categoryWordRe.FindAllString(part, -1), func(w string) bool {
			return !strings.Contains("(),.&/", w) && !slices.Contains(categoryWords, strings.ToLower(w))
		})
		out := strings.Join(kept, " ")
		for _, r := range [][2]string{{" ,", ","}, {" .", "."}, {" )", ")"}, {"( ", "("}, {" / ", "/"}, {"(,", "("}, {"( ", "("}, {"()", ""}} {
			out = strings.ReplaceAll(out, r[0], r[1])
		}
		parts[i] = strings.Trim(out, " ,.&/")
	}
	return strings.Trim(strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), " - "), " -")
}
