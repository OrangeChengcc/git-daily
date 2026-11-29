import { projectPresentation } from "@/features/projects/presentation";
import type { Project } from "@/features/projects/types";

const knownProjects = [
  { id: "ollama/ollama", description: "在自己的电脑上运行大语言模型，探索本地 AI 的可能。", language: "Go", topics: ["AI", "LLM", "本地部署"] },
  { id: "langgenius/dify", description: "用可视化工作流搭建 AI 应用，连接知识库、模型与日常任务。", language: "TypeScript", topics: ["AI", "工作流", "RAG"] },
  { id: "browser-use/browser-use", description: "让 AI Agent 理解网页，并在浏览器里完成重复工作。", language: "Python", topics: ["AI Agent", "浏览器", "自动化"] },
  { id: "excalidraw/excalidraw", description: "手绘风格的开源白板，用图表和草图记录转瞬即逝的想法。", language: "TypeScript", topics: ["白板", "设计", "协作"] },
  { id: "toeverything/AFFiNE", description: "把文档、白板和数据库放在一起，搭建自己的知识空间。", language: "TypeScript", topics: ["知识库", "笔记", "自托管"] },
  { id: "AppFlowy-IO/AppFlowy", description: "可自托管的工作空间，让项目、笔记和任务保持井井有条。", language: "Dart", topics: ["笔记", "效率", "自托管"] },
  { id: "shadcn-ui/ui", description: "开放、可组合的 UI 组件，为下一个网页找到合适的起点。", language: "TypeScript", topics: ["React", "UI", "设计系统"] },
  { id: "astral-sh/uv", description: "用 Rust 构建的极速 Python 包与项目管理工具。", language: "Rust", topics: ["Python", "包管理", "开发工具"] },
  { id: "jesseduffield/lazygit", description: "终端里的 Git 图形界面，让提交、分支与历史更容易掌握。", language: "Go", topics: ["Git", "终端", "开发工具"] },
  { id: "pocketbase/pocketbase", description: "一个文件即可运行的后端，内置数据库与身份验证。", language: "Go", topics: ["后端", "数据库", "自托管"] },
  { id: "microsoft/markitdown", description: "把文档、表格和演示文稿转换成 Markdown，让资料更容易整理。", language: "Python", topics: ["Markdown", "文档", "数据处理"] },
  { id: "immich-app/immich", description: "将照片和视频保存在自己的服务器，整理属于自己的影像记忆。", language: "TypeScript", topics: ["相册", "自托管", "照片"] },
];

export function favoriteProjectFallback(id: string): Project {
  const knownProject = knownProjects.find((project) => project.id === id);
  return {
    id,
    fullName: id,
    ...projectPresentation(id),
    description: knownProject?.description ?? "已收藏的 GitHub 项目",
    language: knownProject?.language ?? "未指定语言",
    stars: null,
    topics: knownProject?.topics ?? [],
    disabled: false,
    fork: false,
    isTemplate: false,
    archived: false,
    dataAvailable: false,
  };
}
