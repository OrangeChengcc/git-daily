import Image from "next/image";

export function BrandMark() {
  return <>
    <Image className="brand-icon" src="/logo-84.png" alt="" width={28} height={28} loading="eager" unoptimized />
    <span>GitDaily</span>
  </>;
}
