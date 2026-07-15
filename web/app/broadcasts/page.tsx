import { redirect } from "next/navigation";

// /broadcasts has no landing view of its own — open the default tab.
export default function BroadcastsIndex() {
  redirect("/broadcasts/campaigns");
}
