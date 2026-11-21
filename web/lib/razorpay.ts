// Razorpay Checkout.js — the one loader shared by every CRM payment surface
// (plan subscriptions on /billing, message packs in MessageLimitModal).

export type RazorpayInstance = { open: () => void; on: (e: string, cb: (r: unknown) => void) => void };

declare global {
  interface Window {
    Razorpay?: new (options: Record<string, unknown>) => RazorpayInstance;
  }
}

const SRC = "https://checkout.razorpay.com/v1/checkout.js";
let loading: Promise<void> | null = null;

/** Loads Checkout.js once; resolves when window.Razorpay is available. */
export function loadRazorpay(): Promise<void> {
  if (typeof window === "undefined") return Promise.reject(new Error("no window"));
  if (window.Razorpay) return Promise.resolve();
  if (!loading) {
    loading = new Promise<void>((resolve, reject) => {
      const s = document.createElement("script");
      s.src = SRC;
      s.async = true;
      s.onload = () => resolve();
      s.onerror = () => {
        loading = null;
        reject(new Error("Couldn't load the payment window — check your connection and try again."));
      };
      document.body.appendChild(s);
    });
  }
  return loading;
}
