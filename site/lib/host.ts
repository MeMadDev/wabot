import { PETS_HOST, ROOT_DOMAIN } from "./config";

/** Lowercased host with any :port removed. */
export function normalizeHost(host: string | null | undefined): string {
  return (host ?? "").toLowerCase().replace(/:\d+$/, "");
}

/** True when the request is for pets.smartseller.in. */
export function isPetsHost(host: string | null | undefined): boolean {
  return normalizeHost(host) === PETS_HOST;
}

/** True for the production marketing hosts (smartseller.in, www.smartseller.in). */
export function isMainHost(host: string | null | undefined): boolean {
  const h = normalizeHost(host);
  return h === ROOT_DOMAIN || h === `www.${ROOT_DOMAIN}`;
}
