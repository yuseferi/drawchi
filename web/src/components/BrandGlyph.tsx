/** The drawing vault glyph, designed to inherit its surrounding color. */
export default function BrandGlyph({ size = 24 }: { size?: number }) {
  return <svg aria-hidden="true" width={size} height={size} viewBox="0 0 100 100" fill="none" stroke="currentColor" strokeWidth="6.5" strokeLinecap="round" strokeLinejoin="round"><path d="M50 20 C66 20 80 32 80 49 C81 66 67 80 50 80 C33 81 20 67 20 50 C19 33 33 20 50 20 Z"/><path d="M50 34 L66 50 L50 66 L34 50 Z"/></svg>;
}
