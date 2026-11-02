"use client";

export default function ProjectDetailError({ reset }: { reset: () => void }) {
  return <main className="shell empty repository-pending" role="alert">
    <h1>项目详情暂时无法加载</h1>
    <p>请稍后重试。</p>
    <button className="repository-button" type="button" onClick={reset}>重新加载</button>
  </main>;
}
