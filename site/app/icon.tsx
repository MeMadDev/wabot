import { ImageResponse } from "next/og";

// Favicon — the orange "S" mark, generated at build (no .ico asset to maintain).
export const size = { width: 32, height: 32 };
export const contentType = "image/png";

export default function Icon() {
  return new ImageResponse(
    (
      <div
        style={{
          width: "100%",
          height: "100%",
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          background: "#f97316",
          color: "#ffffff",
          fontSize: 22,
          fontWeight: 800,
          borderRadius: 7,
        }}
      >
        S
      </div>
    ),
    { ...size },
  );
}
