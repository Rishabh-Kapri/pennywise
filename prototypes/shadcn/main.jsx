import { useState } from "react";
import { createRoot } from "react-dom/client";
import {
  ArrowLeftRight,
  Wallet,
  Settings,
  Plus,
  Search,
  Moon,
  Sun,
  ShoppingBasket,
  Coffee,
  Car,
  House,
  BriefcaseBusiness,
  Play,
  ShoppingBag,
  ArrowUpRight,
  ArrowDownLeft,
  Scale,
  ChevronRight,
  Check,
  CheckCircle2,
  Monitor,
  CalendarDays,
} from "lucide-react";
import logo from "../../react-frontend/public/logo-mark.svg";
import { Button } from "./ui/button";
import { Badge } from "./ui/badge";
import { Input } from "./ui/input";
import { Tabs, TabsList, TabsTrigger } from "./ui/tabs";
import { Switch } from "./ui/switch";
import { Sheet, SheetContent, SheetTitle, SheetDescription } from "./ui/sheet";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableHead,
  TableCell,
} from "./ui/table";

const categories = {
  Groceries: [ShoppingBasket, "#12815d", 900, 100],
  "Dining out": [Coffee, "#b66127", 0, 4000],
  Transport: [Car, "#346bcc", 600, 2000],
  Rent: [House, "#7460c0", 0, 24000],
  Subscriptions: [Play, "#cc466a", 0, 1200],
  Shopping: [ShoppingBag, "#337597", 0, 3000],
  Income: [BriefcaseBusiness, "#108367", 0, 0],
};
const accounts = ["HDFC Bank", "ICICI Credit Card", "SBI Savings"];
const initial = [
  ["BigBasket", -500, 29, "Groceries", 0, "Weekly groceries"],
  ["Blue Tokai Coffee", -340, 29, "Dining out", 1, "Coffee with Maya"],
  ["Uber", -286, 28, "Transport", 0, "Ride home"],
  ["Netflix", -649, 27, "Subscriptions", 1, "Monthly plan"],
  ["Myntra", -1890, 23, "Shopping", 1, "Winter jacket"],
  ["Olive Bistro", -2150, 21, "Dining out", 0, "Dinner"],
  ["Indian Railways", -1440, 18, "Transport", 0, "Train tickets"],
  ["Apartment rent", -24000, 3, "Rent", 0, "December rent"],
  ["Acme Studio", 85000, 1, "Income", 0, "December salary"],
].map(([name, amount, day, category, account, note], id) => ({
  name,
  amount,
  day,
  category,
  account: accounts[account],
  note,
  id,
  cleared: id !== 2,
}));
const money = (n) =>
  (n < 0 ? "−" : "") +
  "₹" +
  Math.abs(n).toLocaleString("en-IN", { maximumFractionDigits: 2 });
const sum = (ns) => Math.round(ns.reduce((s, n) => s + n, 0) * 100) / 100;
const expenses = Object.keys(categories).filter((c) => c !== "Income");
function Icon({ category, large = false }) {
  const [Symbol, color] = categories[category];
  return (
    <span
      className={"icon " + (large ? "size-14 rounded-2xl" : "")}
      style={{ background: color + "19" }}
    >
      <Symbol size={large ? 26 : 18} color={color} />
    </span>
  );
}
function Segments({ items, value, onChange }) {
  return (
    <Tabs value={value} onValueChange={onChange}>
      <TabsList>
        {items.map((item) => (
          <TabsTrigger key={item} value={item}>
            {item}
          </TabsTrigger>
        ))}
      </TabsList>
    </Tabs>
  );
}
function Totals({ items, hide }) {
  return (
    <div className="panel grid grid-cols-3 divide-x">
      {items.map(([label, n, Symbol, tone]) => (
        <div key={label} className="p-2.5 sm:p-5 relative">
          <div className="flex items-center gap-2 mb-1 text-muted-foreground text-[11px] sm:text-sm">
            <Symbol className={"hidden sm:block size-4 " + tone} />
            {label}
          </div>
          <div className="total">{hide ? "••••" : money(n)}</div>
        </div>
      ))}
    </div>
  );
}
function Options({ label, items, value, onChange }) {
  return (
    <select
      aria-label={label}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    >
      {items.map((item) => (
        <option key={item}>{item}</option>
      ))}
    </select>
  );
}
function Ledger({ rows, open, compact, hide }) {
  const [query, search] = useState("");
  const [type, filter] = useState("All");
  const [bank, setBank] = useState("All accounts");
  const filtered = rows.filter(
    (r) =>
      (bank === "All accounts" || bank === r.account) &&
      (type === "All" || (type === "Income" ? r.amount > 0 : r.amount < 0)) &&
      [r.name, r.category, r.note]
        .join(" ")
        .toLowerCase()
        .includes(query.toLowerCase()),
  );
  const income = sum(filtered.filter((r) => r.amount > 0).map((r) => r.amount));
  const spent = -sum(filtered.filter((r) => r.amount < 0).map((r) => r.amount));
  return (
    <>
      <div className="line">
        <h1>Transactions</h1>
        <Button
          onClick={() =>
            open({
              name: "",
              amount: 0,
              day: 29,
              category: "Groceries",
              account: accounts[0],
              note: "",
              cleared: true,
            })
          }
        >
          <Plus />
          <span>
            Add<span className="hidden sm:inline"> transaction</span>
          </span>
        </Button>
      </div>
      <Totals
        hide={hide}
        items={[
          ["Income", income, ArrowDownLeft, "text-good"],
          ["Spending", spent, ArrowUpRight, "text-brand"],
          ["Net flow", income - spent, Scale, "text-foreground"],
        ]}
      />
      <div className="flex gap-2 flex-wrap items-center">
        <div className="relative grow basis-full sm:basis-44">
          <Search className="absolute top-2.5 left-3 text-muted-foreground size-4" />
          <Input
            aria-label="Search transactions"
            placeholder="Search payees, categories, notes…"
            className="pl-9"
            value={query}
            onChange={(e) => search(e.target.value)}
          />
        </div>
        <div className="max-sm:flex-1 max-sm:min-w-0">
          <Options
            label="Account"
            items={["All accounts", ...accounts]}
            value={bank}
            onChange={setBank}
          />
        </div>
        <Segments
          items={["All", "Income", "Expenses"]}
          value={type}
          onChange={filter}
        />
      </div>
      <div className="panel">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Payee</TableHead>
              <TableHead className="hidden sm:table-cell">Date</TableHead>
              <TableHead className="hidden lg:table-cell">Account</TableHead>
              <TableHead className="hidden sm:table-cell">Category</TableHead>
              <TableHead className="hidden md:table-cell">Status</TableHead>
              <TableHead className="text-right">Amount</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {filtered.map((r) => (
              <TableRow
                className="cursor-pointer group"
                key={r.id}
                onClick={() => open(r)}
              >
                <TableCell className={compact ? "py-1" : ""}>
                  <button className="flex gap-3 items-center text-left">
                    <Icon category={r.category} />
                    <span className="font-medium max-w-36 sm:max-w-48 truncate">
                      {r.name}
                      <small className="block sm:hidden font-normal">
                        {r.day} Dec · {r.category}
                      </small>
                    </span>
                  </button>
                </TableCell>
                <TableCell className="hidden sm:table-cell text-muted-foreground">
                  {r.day} Dec
                </TableCell>
                <TableCell className="hidden lg:table-cell text-muted-foreground">
                  {r.account}
                </TableCell>
                <TableCell className="hidden sm:table-cell">
                  <Badge variant="secondary">{r.category}</Badge>
                </TableCell>
                <TableCell className="hidden md:table-cell">
                  {r.cleared ? (
                    <span className="flex items-center gap-1.5 text-xs text-good">
                      <CheckCircle2 size={14} />
                      Cleared
                    </span>
                  ) : (
                    <Badge variant="outline">Pending</Badge>
                  )}
                </TableCell>
                <TableCell
                  className={
                    "text-right font-medium " +
                    (r.amount > 0 ? "text-good" : "")
                  }
                >
                  {hide ? "••••" : (r.amount > 0 ? "+" : "") + money(r.amount)}
                  <ChevronRight className="inline size-4 ml-2 text-muted-foreground group-hover:translate-x-1 transition-transform" />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        {!filtered.length && (
          <p className="p-8 text-center text-muted-foreground">
            No matching transactions
          </p>
        )}
      </div>
    </>
  );
}
function Details({ row, save, close }) {
  const [draft, set] = useState(row);
  const [value, amount] = useState(Math.abs(row.amount) || "");
  const update = (patch) => set({ ...draft, ...patch });
  const income = draft.category === "Income";
  return (
    <form
      className="p-5 pb-0 grid gap-4 overflow-auto"
      onSubmit={(e) => {
        e.preventDefault();
        save({
          ...draft,
          name: draft.name.trim(),
          amount: Number(value) * (income ? 1 : -1),
        });
      }}
    >
      <div>
        <SheetTitle>
          {row.id == null ? "Add transaction" : "Transaction details"}
        </SheetTitle>
        <SheetDescription>
          {draft.day} December 2026 · {draft.account}
        </SheetDescription>
      </div>
      <div className="flex flex-col items-center rounded-2xl py-3 bg-muted gap-1">
        <Icon category={draft.category} large />
        <strong className="text-base max-w-full truncate px-4">
          {draft.name || "New payee"}
        </strong>
        <h1>
          {income ? "+" : "−"}
          {money(Number(value))}
        </h1>
      </div>
      <Segments
        items={["Expense", "Income"]}
        value={income ? "Income" : "Expense"}
        onChange={(t) =>
          update({ category: t === "Expense" ? "Groceries" : "Income" })
        }
      />
      <label>
        Payee
        <Input
          required
          pattern=".*\S.*"
          value={draft.name}
          onChange={(e) => update({ name: e.target.value })}
        />
      </label>
      <div className="grid grid-cols-2 gap-3">
        <label>
          Amount (₹)
          <Input
            required
            type="number"
            min=".01"
            step=".01"
            value={value}
            onChange={(e) => amount(e.target.value)}
          />
        </label>
        <label>
          Date
          <Input
            required
            type="date"
            min="2026-12-01"
            max="2026-12-31"
            value={"2026-12-" + String(draft.day).padStart(2, "0")}
            onChange={(e) => update({ day: Number(e.target.value.slice(-2)) })}
          />
        </label>
      </div>
      {!income && (
        <label>
          Category
          <Options
            label="Category"
            items={expenses}
            value={draft.category}
            onChange={(category) => update({ category })}
          />
        </label>
      )}
      <label>
        Account
        <Options
          label="Account"
          items={accounts}
          value={draft.account}
          onChange={(account) => update({ account })}
        />
      </label>
      <label>
        Note
        <Input
          value={draft.note}
          onChange={(e) => update({ note: e.target.value })}
        />
      </label>
      <label className="line">
        Cleared
        <Switch
          checked={draft.cleared}
          onCheckedChange={(cleared) => update({ cleared })}
        />
      </label>
      <div className="line py-4 border-t sticky bottom-0 bg-background">
        <Button type="button" variant="outline" onClick={close}>
          Cancel
        </Button>
        <Button disabled={!draft.name.trim()}>
          <Check />
          Save transaction
        </Button>
      </div>
    </form>
  );
}
function Budget({ rows, assigned, assign }) {
  const income = sum(rows.filter((r) => r.amount > 0).map((r) => r.amount));
  const total = sum(Object.values(assigned));
  const spent = -sum(rows.filter((r) => r.amount < 0).map((r) => r.amount));
  const carry = sum(expenses.map((c) => categories[c][2]));
  return (
    <>
      <h1>Budget</h1>
      <div className="rounded-2xl bg-[#18273c] text-white p-5 sm:p-7 flex gap-6 flex-wrap items-center justify-between">
        <div>
          <p className="text-blue-200 mb-1">
            {total > income ? "Overassigned" : "Ready to assign"}
          </p>
          <div className="text-4xl font-semibold tracking-tight">
            {money(Math.abs(income - total))}
          </div>
        </div>
        <div className="grow max-w-md">
          <div className="line text-xs sm:text-sm">
            <span>{money(total)} assigned</span>
            <span>{money(income)} income</span>
          </div>
          <div className="rounded-full bg-white/20 h-2 my-3">
            <div
              className="bar bg-blue-300 rounded-full h-full"
              style={{
                width: Math.min((total / (income || 1)) * 100, 100) + "%",
              }}
            />
          </div>
          <p className="text-xs text-blue-100">
            {money(carry)} carried forward in categories
          </p>
        </div>
      </div>
      <div className="line">
        <h2>Categories</h2>
        <small>Update assigned amounts below</small>
      </div>
      <div className="panel">
        <Table>
          <TableHeader>
            <TableRow>
              {[
                "Category",
                "Carried over",
                "Assigned",
                "Spent",
                "Available",
              ].map((t, i) => (
                <TableHead
                  key={t}
                  className={
                    i === 0
                      ? ""
                      : "text-right " +
                        (i === 1 || i === 3 ? "hidden sm:table-cell" : "")
                  }
                >
                  {t}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {expenses.map((c) => {
              const rollover = categories[c][2];
              const funds = sum([rollover, assigned[c]]);
              const used = -sum(
                rows.filter((r) => r.category === c).map((r) => r.amount),
              );
              const remaining = sum([funds, -used]);
              return (
                <TableRow key={c}>
                  <TableCell>
                    <div className="flex items-center gap-3">
                      <div className="hidden sm:block">
                        <Icon category={c} />
                      </div>
                      <div className="w-24 sm:w-36">
                        <div className="font-medium text-xs sm:text-sm">
                          {c}
                        </div>
                        <div className="bg-muted mt-2 h-1.5 rounded-full">
                          <div
                            className={
                              "bar h-full rounded-full transition-all " +
                              (remaining < 0
                                ? "bg-destructive"
                                : "bg-[#79a9e8]")
                            }
                            style={{
                              width:
                                Math.min(100, (used / (funds || 0.01)) * 100) +
                                "%",
                            }}
                          />
                        </div>
                        <div className="sm:hidden text-[10px] mt-1 text-muted-foreground">
                          {money(used)} of {money(funds)}
                        </div>
                      </div>
                    </div>
                  </TableCell>
                  <TableCell className="hidden sm:table-cell text-right text-muted-foreground">
                    {money(rollover)}
                  </TableCell>
                  <TableCell>
                    <Input
                      aria-label={c + " assigned"}
                      className="ml-auto text-right w-20 sm:w-28 px-1 sm:px-3"
                      type="number"
                      min="0"
                      step=".01"
                      value={assigned[c] || ""}
                      placeholder="0"
                      onChange={(e) =>
                        assign({
                          ...assigned,
                          [c]: Math.max(
                            0,
                            Math.round(Number(e.target.value) * 100) / 100,
                          ),
                        })
                      }
                    />
                  </TableCell>
                  <TableCell className="hidden sm:table-cell text-right">
                    {money(used)}
                  </TableCell>
                  <TableCell className="text-right">
                    <Badge
                      className={
                        remaining < 0
                          ? "text-destructive bg-destructive/10"
                          : "bg-good/10 text-good"
                      }
                    >
                      {money(remaining)}
                    </Badge>
                  </TableCell>
                </TableRow>
              );
            })}
            <TableRow className="font-semibold bg-muted">
              <TableCell>Total</TableCell>
              <TableCell className="hidden sm:table-cell text-right">
                {money(carry)}
              </TableCell>
              <TableCell className="text-right">{money(total)}</TableCell>
              <TableCell className="hidden sm:table-cell text-right">
                {money(spent)}
              </TableCell>
              <TableCell className="text-right">
                {money(sum([total, carry, -spent]))}
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
      <small>
        Bars show spending against assigned funds plus carryover. Red marks
        categories with a negative balance.
      </small>
    </>
  );
}
function Preferences({ prefs, change }) {
  const [section, select] = useState("General");
  const options = {
    General: [
      ["compact", "Compact rows", "Fit more transactions on screen."],
      [
        "hide",
        "Hide balances",
        "Mask totals and transaction amounts in the list.",
      ],
    ],
    Automation: [
      ["mail", "Bank email imports", "Create transactions from bank alerts."],
      [
        "review",
        "Review suggestions",
        "Ask before applying suggested categories.",
      ],
    ],
  };
  return (
    <>
      <h1>Settings</h1>
      <Segments
        items={Object.keys(options)}
        value={section}
        onChange={select}
      />
      {section === "General" && (
        <div className="panel p-5 space-y-4">
          <div>
            <h2>Appearance</h2>
            <small>Choose how Pennywise looks on this device.</small>
          </div>
          <div className="grid grid-cols-3 gap-3">
            {["Light", "Dark", "System"].map((t, i) => {
              const Symbol = [Sun, Moon, Monitor][i];
              return (
                <button
                  key={t}
                  aria-pressed={prefs.theme === t}
                  className={
                    "border rounded-xl p-2 " +
                    (prefs.theme === t ? "border-brand ring-1 ring-brand" : "")
                  }
                  onClick={() => change({ theme: t })}
                >
                  <div
                    className={
                      "p-3 rounded-lg " +
                      [
                        "bg-slate-100",
                        "bg-zinc-900",
                        "bg-linear-to-br from-slate-100 from-50% to-zinc-900 to-50%",
                      ][i]
                    }
                  >
                    <div
                      className={
                        "rounded-md p-2 shadow-xs " +
                        (i === 1 ? "bg-zinc-800" : "bg-white")
                      }
                    >
                      <div className="h-2 bg-blue-400 w-1/3 rounded" />
                      <div className="h-1.5 bg-slate-400/40 rounded mt-2" />
                      <div className="h-1.5 bg-slate-400/40 w-3/4 rounded mt-2" />
                    </div>
                  </div>
                  <div className="flex gap-1.5 items-center justify-center text-xs sm:text-sm font-medium pt-2">
                    <Symbol size={14} />
                    {t}
                    {prefs.theme === t && (
                      <Check className="hidden sm:block text-brand" size={16} />
                    )}
                  </div>
                </button>
              );
            })}
          </div>
        </div>
      )}
      <div className="panel divide-y">
        <h2 className="p-5">
          {section === "General" ? "Transactions" : "Import preferences"}
        </h2>
        {options[section].map(([key, label, hint]) => (
          <label key={key} className="line p-5">
            <span>
              {label}
              <small className="block font-normal mt-1">{hint}</small>
            </span>
            <Switch
              checked={prefs[key]}
              onCheckedChange={(v) => change({ [key]: v })}
            />
          </label>
        ))}
      </div>
      <small>
        Preview only. Changes reset on reload. No bank or email accounts are
        connected.
      </small>
    </>
  );
}
function App() {
  const [page, navigate] = useState("Transactions");
  const [rows, setRows] = useState(initial);
  const [row, open] = useState(null);
  const [assigned, assign] = useState(
    Object.fromEntries(expenses.map((c) => [c, categories[c][3]])),
  );
  const [prefs, setPrefs] = useState({
    theme: "Light",
    compact: false,
    hide: false,
    mail: true,
    review: true,
  });
  const change = (patch) => setPrefs({ ...prefs, ...patch });
  const dark =
    prefs.theme === "Dark" ||
    (prefs.theme === "System" &&
      matchMedia("(prefers-color-scheme:dark)").matches);
  document.documentElement.classList.toggle("dark", dark);
  function save(item) {
    setRows(
      [
        { ...item, id: item.id ?? rows.length },
        ...rows.filter((r) => r.id !== item.id),
      ].sort((a, b) => b.day - a.day),
    );
    open(null);
  }
  return (
    <>
      <header className="border-b">
        <div className="wrap flex items-center gap-4 sm:gap-6 py-3 flex-wrap">
          <div className="flex items-center gap-2 font-semibold text-lg tracking-tight">
            <img src={logo} width="30" alt="" />
            Pennywise
          </div>
          <nav className="flex gap-1 max-sm:order-last max-sm:w-full max-sm:justify-between">
            {[
              ["Transactions", ArrowLeftRight],
              ["Budget", Wallet],
              ["Settings", Settings],
            ].map(([name, Symbol]) => (
              <Button
                key={name}
                variant={page === name ? "secondary" : "ghost"}
                className={
                  "max-sm:px-2 max-sm:text-xs " +
                  (page === name
                    ? "text-brand bg-brand/10"
                    : "text-muted-foreground")
                }
                onClick={() => navigate(name)}
              >
                <Symbol />
                {name}
              </Button>
            ))}
          </nav>
          <div className="flex items-center gap-3 ml-auto">
            <Button
              variant="ghost"
              size="icon"
              aria-label="Toggle theme"
              onClick={() => change({ theme: dark ? "Light" : "Dark" })}
            >
              {dark ? <Sun /> : <Moon />}
            </Button>
            <span className="bg-blue-100 text-blue-900 size-8 rounded-full grid place-items-center font-medium text-xs">
              AR
            </span>
          </div>
        </div>
      </header>
      <main
        key={page}
        className={
          "wrap py-6 sm:py-9 space-y-5 " +
          (page === "Settings" ? "max-w-3xl" : "")
        }
      >
        <div className="flex items-center gap-2 text-muted-foreground text-xs font-medium">
          <Wallet size={15} />
          Personal budget
          {page !== "Settings" && (
            <>
              <ChevronRight size={13} />
              <CalendarDays size={14} />
              December 2026
            </>
          )}
        </div>
        {page === "Transactions" ? (
          <Ledger
            rows={rows}
            open={open}
            compact={prefs.compact}
            hide={prefs.hide}
          />
        ) : page === "Budget" ? (
          <Budget {...{ rows, assigned, assign }} />
        ) : (
          <Preferences {...{ prefs, change }} />
        )}
      </main>
      <Sheet open={!!row} onOpenChange={(v) => !v && open(null)}>
        <SheetContent
          className="w-full sm:max-w-md"
          onOpenAutoFocus={(e) => e.preventDefault()}
        >
          {row && <Details row={row} save={save} close={() => open(null)} />}
        </SheetContent>
      </Sheet>
    </>
  );
}
createRoot(document.getElementById("root")).render(<App />);
