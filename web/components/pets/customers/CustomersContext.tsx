"use client";

import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { useVertical } from "@/components/VerticalProvider";
import { listPetCustomers, type PetCustomer } from "@/lib/petApi";

// The Customers & pets list, loaded once for the master-detail layout: the list (and the
// Reminders overview) read it; the detail writes back what it changed (`upsert`) so the
// row's pets and reminders chip stay in step without a refetch.

export type CustomersState = { kind: "loading" } | { kind: "error" } | { kind: "ready"; customers: PetCustomer[] };

type Ctx = {
  state: CustomersState;
  reload: () => void;
  upsert: (c: PetCustomer) => void;
};

const CustomersCtx = createContext<Ctx | null>(null);

export function CustomersProvider({ children }: { children: React.ReactNode }) {
  const { granted } = useVertical();
  const [state, setState] = useState<CustomersState>({ kind: "loading" });

  const reload = useCallback(() => {
    setState({ kind: "loading" });
    listPetCustomers()
      .then((customers) => setState({ kind: "ready", customers }))
      .catch(() => setState({ kind: "error" }));
  }, []);

  useEffect(() => {
    if (granted) reload();
  }, [granted, reload]);

  const upsert = useCallback((c: PetCustomer) => {
    setState((s) => {
      if (s.kind !== "ready") return s;
      const i = s.customers.findIndex((x) => x.id === c.id);
      // Keep the list's own last-activity time; the detail shape may not carry it.
      if (i >= 0) {
        const next = s.customers.slice();
        next[i] = { ...c, last_activity_at: c.last_activity_at ?? s.customers[i].last_activity_at };
        return { kind: "ready", customers: next };
      }
      return { kind: "ready", customers: [c, ...s.customers] };
    });
  }, []);

  return <CustomersCtx.Provider value={{ state, reload, upsert }}>{children}</CustomersCtx.Provider>;
}

/** The list state (Customers & pets layout, Reminders: each mounts a provider). */
export function useCustomers(): Ctx {
  const ctx = useContext(CustomersCtx);
  if (!ctx) throw new Error("useCustomers needs a CustomersProvider");
  return ctx;
}
