import { createClient } from "@supabase/supabase-js";

// Browser Supabase client — used ONLY for auth (login/session). Data (bots,
// conversations) always goes through the Go API, never directly to Supabase.
export const supabase = createClient(
  process.env.NEXT_PUBLIC_SUPABASE_URL!,
  process.env.NEXT_PUBLIC_SUPABASE_ANON_KEY!,
);
