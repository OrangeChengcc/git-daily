import Link from "next/link";

export default function ProjectNotFound() {
  return <main className="shell empty repository-pending"><h1>项目未找到</h1><p>这个项目尚未被收录，或链接有误。</p><Link className="repository-button" href="/daily">返回每日推荐</Link></main>;
}
