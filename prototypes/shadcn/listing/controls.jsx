import { useState } from "react";
import {
  CalendarDots as CalendarDays,
  CaretDown,
  X,
  Basket,
  ForkKnife,
  Car,
  PlayCircle,
  ShoppingBag,
  House,
  Wallet,
  Tag,
  Storefront,
  Check,
} from "@phosphor-icons/react";
import picker from "@/components/common/pickers/Picker.module.css";
import menu from "@/components/common/pickers/MultiSelectMenu.module.css";
import { AccountLogo } from "@/features/accounts/components/BankLogo/AccountLogo";
import { Button as Base } from "../ui/button";
import { Tabs, TabsList, TabsTrigger } from "../ui/tabs";
import { Badge } from "../ui/badge";
import { Checkbox } from "../ui/checkbox";
import { Popover, PopoverContent, PopoverTrigger } from "../ui/popover";
import { Calendar } from "../ui/calendar";
import {
  Command,
  CommandInput,
  CommandList,
  CommandItem,
  CommandEmpty,
  CommandGroup,
} from "../ui/command";
import { buttonClassName } from "@/components/common/Button/buttonClassName";
import styles from "@/features/transactions/components/TransactionRow/SelectBox.module.css";
import { categoryGroups, choices } from "./listings";
export function Button({ variant, size, className, ...rest }) {
  return (
    <Base
      className={buttonClassName({ variant, size, className })}
      size={size === "md" ? "default" : size}
      variant={
        { primary: "default", ghost: "ghost", danger: "destructive" }[
          variant
        ] ?? "outline"
      }
      {...rest}
    />
  );
}
export function SelectBox({
  checked,
  indeterminate,
  onChange,
  inRow,
  ...rest
}) {
  return (
    <label
      className={styles.cell}
      data-bulk-select={inRow}
      onClick={(e) => e.stopPropagation()}
    >
      <Checkbox
        checked={indeterminate ? "indeterminate" : checked}
        onCheckedChange={onChange}
        {...rest}
      />
    </label>
  );
}
export function Segmented({ label, value, onChange, options }) {
  return (
    <Tabs value={value} onValueChange={onChange}>
      <TabsList aria-label={label}>
        {options.map((o) => (
          <TabsTrigger key={o.value} value={o.value} title={o.title}>
            {o.label}
          </TabsTrigger>
        ))}
      </TabsList>
    </Tabs>
  );
}
const categoryIcons = {
  Groceries: Basket,
  "Dining out": ForkKnife,
  Transport: Car,
  Subscriptions: PlayCircle,
  Shopping: ShoppingBag,
  Rent: House,
  Income: Wallet,
};
function OptionIcon({ field, name }) {
  if (field === "account")
    return <AccountLogo accountId={name} name={name} size="sm" />;
  const Icon = field === "tag" ? Tag : (categoryIcons[name] ?? Storefront);
  return <Icon size={18} weight="duotone" aria-hidden />;
}
function Picker({
  field,
  selectedIds,
  value,
  placeholder,
  onClick,
  onChangeMultiple,
  counts,
  autoFocus,
}) {
  const [open, set] = useState(!!autoFocus);
  const selected = selectedIds ?? [value];
  const items = [...choices[field]].sort(
    (a, b) => Number(!!counts?.[b]) - Number(!!counts?.[a]),
  );
  const title = selectedIds ? selectedIds[0] : value;
  const noun = {
    account: "accounts",
    tag: "tags",
    payee: "payees",
    category: "categories",
  }[field];
  const [query, search] = useState("");
  const other = items.filter((n) => counts && !counts[n]);
  const grouped = field === "category" && !selectedIds;
  const sections = grouped
    ? categoryGroups
    : other.length && other.length < items.length
      ? [
          ["In these results", items.filter((n) => counts[n])],
          ["Other " + noun, other],
        ]
      : [["", items]];
  function close() {
    search("");
    set(false);
  }
  function choose(name) {
    if (!selectedIds) {
      onClick(name, name);
      set(false);
      return;
    }
    const ids = selected.includes(name)
      ? selected.filter((n) => n !== name)
      : [...selected, name];
    onChangeMultiple(ids, ids);
    search("");
  }
  return (
    <Popover open={open} onOpenChange={(next) => (next ? set(true) : close())}>
      <PopoverTrigger asChild>
        <Base
          variant="outline"
          role="combobox"
          aria-label={"Choose " + field}
          className={[
            picker.formTrigger,
            menu.trigger,
            open && picker.open,
            !title && picker.placeholderText,
          ]
            .filter(Boolean)
            .join(" ")}
        >
          <span className="truncate">{title || placeholder || "Select"}</span>
          {selectedIds?.length > 1 && (
            <span className={menu.more}>+{selectedIds.length - 1}</span>
          )}
          <CaretDown className="ml-auto opacity-60" />
        </Base>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        collisionPadding={12}
        className="pw-picker p-0"
        data-grouped={grouped}
        sideOffset={6}
      >
        <Command
          loop
          filter={(value, term, keywords = []) =>
            [value, ...keywords].some((label) =>
              label.toLowerCase().includes(term.toLowerCase().trim()),
            )
              ? 1
              : 0
          }
        >
          <CommandInput
            value={query}
            onValueChange={search}
            placeholder={
              grouped ? "Search categories or groups…" : "Search " + noun + "…"
            }
            aria-label={"Search " + noun}
          />
          {selectedIds?.length > 0 && (
            <div className="pw-picks">
              {selectedIds.map((name) => (
                <Badge asChild key={name} variant="secondary">
                  <button
                    aria-label={"Remove " + name}
                    onClick={() => choose(name)}
                  >
                    {name}
                    <X weight="bold" />
                  </button>
                </Badge>
              ))}
            </div>
          )}
          <CommandList>
            <CommandEmpty>No matching {noun}</CommandEmpty>
            {sections.map(([heading, rows]) => (
              <CommandGroup key={heading} heading={heading || undefined}>
                {rows.map((name) => {
                  const picked = selected.includes(name);
                  const term = query.trim();
                  const start = name.toLowerCase().indexOf(term.toLowerCase());
                  return (
                    <CommandItem
                      key={name}
                      value={name}
                      keywords={grouped ? [heading] : undefined}
                      data-picked={picked}
                      onSelect={() => choose(name)}
                    >
                      <OptionIcon name={name} field={field} />
                      <span className="pw-label">
                        {term && start >= 0 ? (
                          <>
                            {name.slice(0, start)}
                            <mark>
                              {name.slice(start, start + term.length)}
                            </mark>
                            {name.slice(start + term.length)}
                          </>
                        ) : (
                          name
                        )}
                      </span>
                      {!!counts?.[name] && (
                        <span className="pw-count">{counts[name]}</span>
                      )}
                      {picked && (
                        <span className="pw-check">
                          <Check weight="bold" />
                        </span>
                      )}
                    </CommandItem>
                  );
                })}
              </CommandGroup>
            ))}
          </CommandList>
        </Command>
        <div className="pw-footer">
          {selectedIds?.length || (!selectedIds && field === "category") ? (
            <Base
              size="sm"
              variant="ghost"
              onClick={() =>
                selectedIds ? onChangeMultiple([], []) : choose("")
              }
            >
              Clear selection
            </Base>
          ) : (
            <span>
              <kbd>↑</kbd> <kbd>↓</kbd> Navigate
            </span>
          )}
          {selectedIds ? (
            <Base size="sm" onClick={close}>
              Done
            </Base>
          ) : (
            <span>
              <kbd>↵</kbd> Select
            </span>
          )}
        </div>
      </PopoverContent>
    </Popover>
  );
}
export const AccountDropdown = (p) => <Picker field="account" {...p} />;
export const CategoryDropdown = (p) => <Picker field="category" {...p} />;
export const PayeeDropdown = (p) => <Picker field="payee" {...p} />;
export const TagFilterDropdown = (p) => (
  <Picker field="tag" {...p} onChangeMultiple={p.onChange} />
);
export function DateDropdown({ value, onClick, placeholder, autoFocus }) {
  const [open, set] = useState(!!autoFocus);
  const date = value ? new Date(value + "T00:00:00") : undefined;
  function pick(day) {
    const key = day
      ? [
          day.getFullYear(),
          String(day.getMonth() + 1).padStart(2, "0"),
          String(day.getDate()).padStart(2, "0"),
        ].join("-")
      : "";
    onClick(key, key);
    set(false);
  }
  return (
    <Popover open={open} onOpenChange={set}>
      <PopoverTrigger asChild>
        <Base
          variant="outline"
          className={[
            picker.formTrigger,
            open && picker.open,
            !value && picker.placeholderText,
          ]
            .filter(Boolean)
            .join(" ")}
        >
          <CalendarDays />
          {date ? date.toLocaleDateString("en-GB") : placeholder}
        </Base>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        className="pw-calendar w-auto p-0"
        collisionPadding={10}
      >
        <Calendar
          mode="single"
          selected={date}
          defaultMonth={date ?? new Date(2026, 11, 1)}
          onSelect={pick}
        />
        <div className="pw-footer">
          <Base size="sm" variant="ghost" onClick={() => pick(new Date())}>
            Today
          </Base>
          <Base
            size="sm"
            variant="ghost"
            onClick={() => {
              const d = new Date();
              d.setDate(d.getDate() - 1);
              pick(d);
            }}
          >
            Yesterday
          </Base>
          {value && !autoFocus && (
            <Base variant="ghost" size="sm" onClick={() => pick()}>
              Clear
            </Base>
          )}
        </div>
      </PopoverContent>
    </Popover>
  );
}
