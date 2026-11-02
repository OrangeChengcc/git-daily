import Image from "next/image";

export function BrandMark() {
  return <>
    <Image className="brand-icon" src="/logo.png" alt="" width={28} height={28} unoptimized />
    <span>GitDaily</span>
  </>;
}
