// The product mark: a case moving through stages (two stage chevrons).
export default function Mark({ size = 24 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" aria-hidden="true">
      <rect width="32" height="32" rx="6" fill="#0f62fe" />
      <path d="M6 10h7l4 6-4 6H6l4-6z" fill="#fff" />
      <path d="M16 10h6l4 6-4 6h-6l4-6z" fill="#fff" fillOpacity=".55" />
    </svg>
  );
}
