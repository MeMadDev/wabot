import { headers } from "next/headers";
import NoticePage from "@/components/NoticePage";
import { isStorefrontHost } from "@/lib/host";

// The app's 404: any unknown CRM URL lands here, inside the normal shell. On a store's
// own host (<slug>.smartseller.in) it is a plain notice with no CRM links.
export default async function NotFound() {
  const storefront = isStorefrontHost((await headers()).get("host") ?? "");
  if (storefront) {
    return <NoticePage eyebrow="Page not found" title="We couldn't find that page" body="The link may be old or mistyped." />;
  }
  return (
    <NoticePage
      eyebrow="Page not found"
      title="We couldn't find that page"
      body="The link may be old or mistyped. Your data is safe — head back and carry on."
      actions={[
        { label: "Go to dashboard", href: "/" },
        { label: "Help center", href: "/help" },
      ]}
    />
  );
}
