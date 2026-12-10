import AIHealthBanner from "@/components/AIHealthBanner";

// The admin chrome and the is_admin gate live in AdminShell (rendered by Chrome for any
// /admin path); a non-admin never reaches this layout. It only adds the AI health banner.
export default function AdminLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      <AIHealthBanner />
      {children}
    </>
  );
}
