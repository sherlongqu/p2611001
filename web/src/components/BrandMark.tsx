export function BrandMark({ size = 30 }: { size?: number }) {
  return (
    <div className="brand-mark" style={{ width: size, height: size }} aria-hidden="true">
      <span className="brand-mark__back" />
      <span className="brand-mark__mid" />
      <span className="brand-mark__front">
        <i />
      </span>
    </div>
  )
}
