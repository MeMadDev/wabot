// Buying WhatsApp message packs (1,000 messages each) — the one checkout flow
// shared by the limit popup (MessageLimitModal) and the Subscriptions page.
// The server sets the amount; verify credits exactly what the checkout recorded.
import { api, type WhatsAppUsage } from "@/lib/api";
import { loadRazorpay } from "@/lib/razorpay";

export const PACK_CHOICES = [1, 5, 10];

type Handlers = {
  onPaid: (out: { added: number; usage: WhatsAppUsage }) => void;
  onError: (message: string) => void;
  /** The payment window closed without a payment (or after an error). */
  onDone: () => void;
};

export async function buyMessagePacks(packs: number, packSize: number, h: Handlers) {
  try {
    await loadRazorpay();
    const co = await api.messagePackCheckout(packs);
    const rzp = new window.Razorpay!({
      key: co.key_id,
      order_id: co.razorpay_order_id,
      amount: co.amount,
      currency: co.currency,
      name: "SmartSeller",
      description: `${(packs * packSize).toLocaleString("en-IN")} WhatsApp messages`,
      theme: { color: "#5448d9" },
      handler: async (resp: unknown) => {
        const r = resp as { razorpay_order_id: string; razorpay_payment_id: string; razorpay_signature: string };
        try {
          h.onPaid(await api.messagePackVerify(r));
        } catch (e) {
          h.onError((e as Error).message);
        } finally {
          h.onDone();
        }
      },
      modal: { ondismiss: h.onDone },
    });
    rzp.on("payment.failed", () => {
      h.onError("Payment failed. Please try again.");
      h.onDone();
    });
    rzp.open();
  } catch (e) {
    h.onError((e as Error).message);
    h.onDone();
  }
}
