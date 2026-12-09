"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, type ApiError, type Product } from "@/lib/api";
import { lookupPetCustomer, type BillPayment, type Pet } from "@/lib/petApi";
import { BILL_LIMITS, buildBill, estimatePaise, LIMIT_COPY, lineKey, loadLanguage, loadPayment, loadRecent, missingHint } from "@/lib/pets/bill";
import { paiseLabel, pushRecent, saveLanguage, savePayment, type DraftLine, type DraftSnapshot, type ReceiptLanguage } from "@/lib/pets/bill";
import { groupPhone, isIndianMobile, itemsLabel, localDigits, NO_AMOUNT } from "@/lib/pets/format";
import { activePets } from "@/lib/pets/consent";
import { isTyping, useMedia } from "@/lib/dom";
import { useVertical } from "@/components/VerticalProvider";
import CustomerZone, { ConsentRowView, consentRow, type Lookup } from "./CustomerZone";
import { usePrefillPhone } from "./usePrefillPhone";
import ItemPicker, { catalogPaise } from "./ItemPicker";
import TicketLines from "./TicketLines";
import BillToast from "./BillToast";
import SendBar from "./SendBar";
import { LanguageZone, PaymentZone } from "./Zones";
import CounterSheets, { type Sheet } from "./CounterSheets";
import { NarrowLayout, SessionStrip, WideLayout } from "./CounterLayout";
import { useBillSend } from "./useBillSend";

// Counter bill (PET_MODE_PLAN App. B §4) — the key pet screen. One draft, four zones
// (customer, items, payment, reminders), filled in any order. 375: one column + a fixed
// send bar. ≥768: item picker left, ticket panel right (tiles from 1280). Sending,
// retries, Undo, receipt polling and the toast live in useBillSend; the shells in
// CounterLayout; the sheets in CounterSheets.

const LOOKUP_DEBOUNCE_MS = 300;

export default function CounterBill() {
  const { refresh: refreshVertical } = useVertical();
  const wide = useMedia("(min-width: 768px)");
  const tiles = useMedia("(min-width: 1280px)");

  // Catalogue
  const [products, setProducts] = useState<Product[] | null>(null);
  const [productsErr, setProductsErr] = useState(false);
  const [recentIds, setRecentIds] = useState<number[]>([]);
  const [search, setSearch] = useState("");

  // Draft
  const [phoneText, setPhoneText] = useState("");
  const phone = localDigits(phoneText);
  const [name, setName] = useState("");
  const [lookup, setLookup] = useState<Lookup>({ kind: "idle" });
  const [lookupNonce, setLookupNonce] = useState(0);
  const [billPet, setBillPet] = useState<string | null>(null);
  const [lines, setLines] = useState<DraftLine[]>([]);
  const [payment, setPayment] = useState<BillPayment>("cash");
  const [language, setLanguage] = useState<ReceiptLanguage>("en");
  const [consent, setConsent] = useState(false);

  const [sheet, setSheet] = useState<Sheet>(null);
  const [pulse, setPulse] = useState<{ id: number; n: number } | null>(null);

  const phoneRef = useRef<HTMLInputElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const lookupSeq = useRef(0);
  /** A pet to select when the next lookup lands (restored draft / a pet just added). */
  const keepPetRef = useRef<string | null | undefined>(undefined);
  /** The next lookup finds a customer created here a moment ago ("+ Pet"). */
  const freshRef = useRef(false);

  const customer = lookup.kind === "found" ? lookup.customer : null;
  const pets = useMemo(() => activePets(customer?.pets), [customer]);
  const row = consentRow(customer);

  const draft: DraftSnapshot = { phone, phoneText, name, lines, payment, language, consent: row === "available" && consent, billPet };

  const applySnapshot = useCallback((s: DraftSnapshot) => {
    keepPetRef.current = s.billPet;
    setPhoneText(s.phoneText ?? s.phone);
    setName(s.name);
    setLines(s.lines);
    setPayment(s.payment);
    setLanguage(s.language);
    setConsent(s.consent);
    setBillPet(s.billPet);
  }, []);

  const bill = useBillSend({
    prepare: (key) => {
      if (missingHint(phone, lines)) return null;
      return { body: buildBill(draft, key, { newCustomer: lookup.kind !== "found", askConsent: row === "available" }), snapshot: draft };
    },
    applySnapshot,
    onSaved: (_b, snapshot) => {
      // Fresh form for the next customer; payment + language stay.
      keepPetRef.current = undefined;
      setPhoneText("");
      setName("");
      setLines([]);
      setConsent(false);
      setBillPet(null);
      setSearch("");
      pushRecent(snapshot.lines.filter((l) => !l.quick && l.product_id != null).map((l) => l.product_id!));
      setRecentIds(loadRecent());
      savePayment(snapshot.payment);
      if (wide) phoneRef.current?.focus();
    },
    onPetNotFound: () => {
      setBillPet(null);
      setLines((ls) => ls.map((l) => (l.pet ? { ...l, pet: undefined } : l)));
      setLookupNonce((n) => n + 1);
    },
    onNotGranted: refreshVertical,
    isFormEmpty: () => !phone && !lines.length,
  });
  const { locked, clearErr, clearSettledToast, restored } = bill;

  const loadProducts = useCallback(() => {
    setProductsErr(false);
    setProducts(null);
    api
      .listCatalogue()
      .then((ps) =>
        setProducts(ps.filter((p) => p.active !== false && p.id != null).sort((a, b) => a.name.localeCompare(b.name, "en-IN", { sensitivity: "base" }))),
      )
      .catch(() => setProductsErr(true));
  }, []);

  useEffect(() => {
    loadProducts();
    setRecentIds(loadRecent());
  }, [loadProducts]);

  // Device defaults — unless an unsent bill came back with its own (useBillSend).
  useEffect(() => {
    if (restored === false) {
      setPayment(loadPayment());
      setLanguage(loadLanguage());
    }
  }, [restored]);
  usePrefillPhone(restored, setPhoneText);

  // The next bill has started (first digit or first item): a settled toast steps aside.
  const started = phone.length > 0 || lines.length > 0;
  useEffect(() => {
    if (started) clearSettledToast();
  }, [started, clearSettledToast]);

  // Lookup, 300 ms after the 10th digit. A stale answer is dropped.
  useEffect(() => {
    const seq = ++lookupSeq.current;
    if (phone.length < 10) {
      setLookup({ kind: "idle" });
      return;
    }
    setLookup((l) => (l.kind === "found" && l.customer.phone.endsWith(phone) ? l : { kind: "loading" }));
    const t = window.setTimeout(() => {
      lookupPetCustomer(phone)
        .then((r) => {
          if (seq !== lookupSeq.current) return;
          const fresh = freshRef.current;
          freshRef.current = false;
          if (r.found) {
            setLookup({ kind: "found", customer: r.customer, fresh });
            const active = activePets(r.customer.pets);
            const keep = keepPetRef.current;
            keepPetRef.current = undefined;
            if (keep !== undefined) setBillPet(keep && active.some((p) => p.id === keep) ? keep : null);
            else setBillPet((cur) => (cur && active.some((p) => p.id === cur) ? cur : active.length === 1 ? active[0].id : null));
          } else {
            setLookup({ kind: "new" });
          }
        })
        .catch((e: ApiError) => {
          if (seq !== lookupSeq.current) return;
          freshRef.current = false;
          setLookup(e.status === 400 ? { kind: "invalid" } : { kind: "error" });
        });
    }, LOOKUP_DEBOUNCE_MS);
    return () => window.clearTimeout(t);
  }, [phone, lookupNonce]);

  const onPhone = (typed: string) => {
    if (locked) return;
    const next = localDigits(typed);
    setPhoneText(typed);
    if (next === phone) return;
    clearErr();
    // A different customer: their pets and consent don't carry over.
    freshRef.current = false;
    setBillPet(null);
    setConsent(false);
    setLines((ls) => (ls.some((l) => l.pet) ? ls.map((l) => (l.pet ? { ...l, pet: undefined } : l)) : ls));
  };

  const productById = useMemo(() => new Map((products ?? []).map((p) => [p.id!, p])), [products]);
  const recent = useMemo(() => recentIds.map((id) => productById.get(id)).filter((p): p is Product => !!p), [recentIds, productById]);
  const qtyById = useMemo(() => {
    const m = new Map<number, number>();
    lines.forEach((l) => l.product_id != null && !l.quick && m.set(l.product_id, (m.get(l.product_id) ?? 0) + l.qty));
    return m;
  }, [lines]);

  const lineLimit = lines.length >= BILL_LIMITS.lines ? LIMIT_COPY.lines : null;
  const quickLimit = lineLimit ?? (lines.filter((l) => l.quick).length >= BILL_LIMITS.quickItems ? LIMIT_COPY.quick : null);

  const addProduct = (p: Product) => {
    if (locked) return;
    clearErr();
    const existing = lines.find((l) => !l.quick && l.product_id === p.id);
    if (existing) {
      // Allowed at the line limit: it's the same line.
      if (existing.qty < BILL_LIMITS.qty) setLines((ls) => ls.map((l) => (l.key === existing.key ? { ...l, qty: l.qty + 1 } : l)));
      setPulse((x) => ({ id: p.id!, n: (x?.n ?? 0) + 1 }));
      return;
    }
    if (lineLimit) return;
    const cp = catalogPaise(p);
    const l: DraftLine = { key: lineKey(), product_id: p.id, name: p.name, qty: 1, catalogPaise: cp, quick: false };
    setLines((ls) => [...ls, l]);
    setPulse((x) => ({ id: p.id!, n: (x?.n ?? 0) + 1 }));
    if (cp == null) setSheet({ kind: "line", key: l.key });
  };

  const setQty = (key: string, qty: number) => {
    if (locked) return;
    clearErr();
    setLines((ls) => (qty < 1 ? ls.filter((l) => l.key !== key) : ls.map((l) => (l.key === key ? { ...l, qty: Math.min(BILL_LIMITS.qty, qty) } : l))));
  };

  const petName = (l: DraftLine) => {
    const id = l.pet === undefined ? billPet : l.pet;
    return id ? (pets.find((p) => p.id === id)?.name ?? null) : null;
  };

  const missing = missingHint(phone, lines);
  const estimate = estimatePaise(lines);

  // Keyboard: "/" search, Ctrl/⌘+Enter send (U = undo lives in the toast).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (sheet) return;
      if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
        e.preventDefault();
        bill.send(bill.phase === "unknown");
      } else if (e.key === "/" && !isTyping(e.target)) {
        e.preventDefault();
        searchRef.current?.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const focusPhone = () => phoneRef.current?.focus();
  const onEdit = <T,>(set: (v: T) => void) => (v: T) => {
    clearErr();
    set(v);
  };

  // ── Pieces ──────────────────────────────────────────────────────────────
  const strip = <SessionStrip bills={bill.sessionBills} onOpen={(b) => setSheet({ kind: "bill", bill: b })} />;

  const customerZone = (
    <CustomerZone
      ref={phoneRef}
      phone={phone}
      phoneText={phoneText}
      onPhone={onPhone}
      name={name}
      onName={onEdit(setName)}
      lookup={lookup}
      billPet={billPet}
      onBillPet={onEdit(setBillPet)}
      onAddPet={() => setSheet({ kind: "pet" })}
    />
  );

  const picker = (
    <ItemPicker
      ref={searchRef}
      products={productsErr ? null : products}
      error={productsErr}
      onRetry={loadProducts}
      recent={recent}
      search={search}
      onSearch={setSearch}
      qtyById={qtyById}
      pulseId={pulse ? pulse.id : null}
      onAdd={addProduct}
      onQuick={() => setSheet({ kind: "quick" })}
      quickLimit={quickLimit}
      lineLimit={lineLimit}
      tiles={tiles}
    />
  );

  const ticketLines = <TicketLines lines={lines} petName={petName} onQty={setQty} onOpen={(key) => !locked && setSheet({ kind: "line", key })} />;
  const paymentZone = <PaymentZone value={payment} onChange={onEdit(setPayment)} />;
  const consentZone = <ConsentRowView row={row} consent={consent} onConsent={onEdit(setConsent)} />;
  const languageZone = (
    <LanguageZone
      value={language}
      onChange={(l) => {
        setLanguage(l);
        saveLanguage(l);
      }}
    />
  );

  const sendBar = (
    <SendBar
      phase={bill.phase}
      totalText={!lines.length || estimate == null ? NO_AMOUNT : paiseLabel(estimate)}
      totalMuted={!lines.length}
      itemsText={lines.length ? itemsLabel(lines) : "No items yet"}
      readBack={phone.length === 10 ? `to ${isIndianMobile(phone) ? groupPhone(phone) : phoneText.trim()}` : null}
      hint={missing}
      error={bill.sendErr}
      compact={!wide}
      onSend={() => bill.send(false)}
      onRetry={() => bill.send(true)}
      onEdit={() => setSheet({ kind: "edit-confirm" })}
    />
  );

  const toastEl = bill.toast && (
    <BillToast
      key={bill.toast.bill.id + (bill.toast.replayed ? ":r" : "")}
      bill={bill.toast.bill}
      replayed={bill.toast.replayed}
      consentNote={bill.toast.consentNote}
      compact={!wide}
      onUndo={bill.undo}
      onDismiss={bill.dismissToast}
      onFocusPhone={focusPhone}
    />
  );

  const closeSheet = () => setSheet(null);
  const sheets = (
    <CounterSheets
      sheet={sheet}
      onClose={closeSheet}
      lines={lines}
      pets={pets}
      owner={customer ? { customer_id: customer.id } : { phone: `+91 ${phone}`, customer_name: name.trim() || undefined }}
      sessionBills={bill.sessionBills}
      onSaveLine={(l) => {
        clearErr();
        setLines((ls) => ls.map((x) => (x.key === l.key ? l : x)));
        closeSheet();
      }}
      onRemoveLine={(key) => {
        setLines((ls) => ls.filter((x) => x.key !== key));
        closeSheet();
      }}
      onAddQuick={(l) => {
        clearErr();
        setLines((ls) => (ls.length >= BILL_LIMITS.lines ? ls : [...ls, l]));
        closeSheet();
      }}
      onPetCreated={(p: Pet) => {
        closeSheet();
        clearErr();
        if (customer) {
          setLookup({ ...lookup, kind: "found", customer: { ...customer, pets: [...customer.pets, p] } });
          setBillPet(p.id);
        } else {
          // The customer was created with the pet: fetch them, still "New customer".
          keepPetRef.current = p.id;
          freshRef.current = true;
          setLookupNonce((n) => n + 1);
        }
      }}
      onEditAnyway={() => {
        bill.editAnyway();
        closeSheet();
      }}
    />
  );

  const slots = {
    strip,
    customer: customerZone,
    picker,
    ticketLines,
    payment: paymentZone,
    consent: consentZone,
    language: languageZone,
    toast: toastEl,
    sendBar,
    sheets,
    locked,
  };
  return wide ? <WideLayout {...slots} /> : <NarrowLayout {...slots} showLines={lines.length > 0 || !!products?.length} />;
}
