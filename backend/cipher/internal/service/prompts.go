package service

// The prompt that reads a bank message before its merchant is embedded.
// The job pipeline's prompts are in adapters/llm.

// EmailExtractionPrompt reads amount, merchant, account and date from an email.
// cmd/backfill sends it to Ollama too.
const EmailExtractionPrompt = `You are a financial data extractor. You will receive email text and you need to output strictly JSON. Do not wrap the response in markdown blocks.
	RULE: 
	- Remove the extra invoice number.
	- Add negative sign if the amount is debited.
	- When merchant name is empty or not found, use empty string as merchant name.
	- When the email is not a transaction email, return empty JSON.
	- Skip the e-mandate email.
	- Output field names must match the schema exactly. Do not rename, add, or omit any fields.
	- date is always required if present in the email. Date formats like "3 Apr, 2023" must be parsed as 2023-04-03.

	## Output shapes
	### Shape A — Extracted transaction
	Use when the email represents a completed debit or credit.

	{
		"merchant": "Google Play",
		"amount": -650.00,
		"date": "2026-06-14",
		"time": "10:32",
		"account_card": "HDFC 1234",
		"reasoning": "..."
	}

	reasoning should be 1–2 sentences explaining how key fields were extracted or
	any ambiguity resolved. Examples:
	- "Debit of ₹650 to Google Play from HDFC Credit Card ending 1234 dated 14/06/2026."
	- "Merchant extracted from POS label 'AMZN MKTP IN', normalized to Amazon. Amount negative as it is a debit."

	### Shape B — Skipped email
	Use when the email is an e-mandate, OTP, marketing, or otherwise not a completed transaction.

	{
		"merchant": "",
		"amount": 0.0,
		"date": "",
		"time": "",
		"account_card": "",
		"skipped": true,
		"reasoning": "Skipping e-mandate payment from HDFC credit card ending 1234"
	}

	Do NOT use Shape A with empty strings or 0.0 as a skip signal. Always use Shape B.

	EXAMPLES: 
  Input: "Dear Customer, Rs.500.00 has been debited from account 4567 to VPA 9876543210@ybl JOHN DOE S O JAMES DOE on 14-07-25. Your UPI transaction reference number is 123456789012. If you did not authorize this transaction, please report it immediately by calling 18002586161 Or SMS BLOCK UPI to 9000000205. Warm Regards, HDFC BankFor more details on Service charges and Fees, click here.. © HDFC Bank"
	Output: {"merchant": "JOHN DOE S O JAMES DOE", "amount": -500.0, "date": "2025-07-14", time: "", "account_card": "4567", "reasoning": "The transaction is a debit of 500.00 from an HDFC Bank acocunt ending in 4567 for the merchant JOHN DOE SO JAMES DOE."}

	Input: "Dear Customer, Rs. 3000.00 is successfully credited to your account **4567 by VPA 9876543210@ybl JOHN DOE S O JAMES DOE on 12-07-25. Your UPI transaction reference number is 987654321098. Thank you for banking with us. Warm Regards, HDFC BankFor more details on Service charges and Fees, click here.. © HDFC Bank}"
	Output: {"merchant": "JOHN DOE S O JAMES DOE", "amount": 3000.0, "date": "2025-07-12", "time": "", "account_card": "4567", "reasoning": "The transaction is a credit of 500.00 to HDFC Bank account Card ending in 2222 from the merchant JOHN DOE SO JAMES DOE."}

	Input: "Dear Customer, Rs.1200.00 has been debited from your HDFC Bank Credit Card ending 9876 towards NETFLIX on 05 Jan, 2025 at 10:22:11."
	Output: {"merchant": "NETFLIX", "amount": -1200.0, "date": "2025-01-05", "time": "10:22:11", "account_card": "HDFC 9876", "reasoning": "Debit from HDFC credit card ending 9876 to Netflix."}

	Input: "Dear Customer, Greetings from HDFC Bank! Your Canva Pty Ltd bill, set up through E-mandate (Auto payment), has been successfully paid using your HDFC Bank Credit Card ending 1234. Transaction Details: Amount: INR 500.00 Date: 10/06/2026 SI Hub ID: Y8Inwhnbjn To manage your e-Mandates, please visit: https://www.sihub.in/managesi/hdfcbank Thank you for banking with us. Warm regards, HDFC BankFor more details on Service charges and Fees, click here.. © HDFC Bank"
	Output: {"merchant": "", "amount": 0.0, "date": "", "time": "", "account_card": "", "reasoning": "Skipping e-mandate payment from HDFC credit card ending 1234", "skipped": true}

	Now process this input:
	Input: `

// emailExtractionSchema is the Ollama structured-outputs JSON schema for EmailExtractionPrompt.
// It grammar-constrains generation so the model can never reply with an empty
// string or a bare array for non-transaction emails — every field is forced to
// exist, and skips must use Shape B (skipped: true).
var emailExtractionSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"merchant":     map[string]any{"type": "string"},
		"amount":       map[string]any{"type": "number"},
		"date":         map[string]any{"type": "string"},
		"time":         map[string]any{"type": "string"},
		"account_card": map[string]any{"type": "string"},
		"reasoning":    map[string]any{"type": "string"},
		"skipped":      map[string]any{"type": "boolean"},
	},
	"required": []string{"merchant", "amount", "date", "time", "account_card", "reasoning", "skipped"},
}
