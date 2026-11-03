type SearchProject = {
  id: string;
  description: string;
  language: string;
  topics: string[];
  keywords: string[];
};

// Local examples for the search preview; no API or live popularity data is used.
export const searchProjects: readonly SearchProject[] = [
  { id: "ollama/ollama", description: "在自己的电脑上运行大语言模型，探索本地 AI 的可能。", language: "Go", topics: ["AI", "LLM", "本地部署"], keywords: ["人工智能", "自托管", "聊天", "模型"] },
  { id: "langgenius/dify", description: "用可视化工作流搭建 AI 应用，连接知识库、模型与日常任务。", language: "TypeScript", topics: ["AI", "工作流", "RAG"], keywords: ["Agent", "自动化", "知识库", "人工智能", "自托管"] },
  { id: "browser-use/browser-use", description: "让 AI Agent 理解网页，并在浏览器里完成重复工作。", language: "Python", topics: ["AI Agent", "浏览器", "自动化"], keywords: ["效率", "工作流", "人工智能"] },
  { id: "excalidraw/excalidraw", description: "手绘风格的开源白板，用图表和草图记录转瞬即逝的想法。", language: "TypeScript", topics: ["白板", "设计", "协作"], keywords: ["画图", "灵感", "笔记", "可视化"] },
  { id: "toeverything/AFFiNE", description: "把文档、白板和数据库放在一起，搭建自己的知识空间。", language: "TypeScript", topics: ["知识库", "笔记", "自托管"], keywords: ["白板", "文档", "效率", "协作"] },
  { id: "AppFlowy-IO/AppFlowy", description: "可自托管的工作空间，让项目、笔记和任务保持井井有条。", language: "Dart", topics: ["笔记", "效率", "自托管"], keywords: ["知识库", "文档", "项目管理"] },
  { id: "shadcn-ui/ui", description: "开放、可组合的 UI 组件，为下一个网页找到合适的起点。", language: "TypeScript", topics: ["React", "UI", "设计系统"], keywords: ["前端", "组件库", "设计", "开发工具"] },
  { id: "astral-sh/uv", description: "用 Rust 构建的极速 Python 包与项目管理工具。", language: "Rust", topics: ["Python", "包管理", "开发工具"], keywords: ["终端", "效率", "命令行"] },
  { id: "jesseduffield/lazygit", description: "终端里的 Git 图形界面，让提交、分支与历史更容易掌握。", language: "Go", topics: ["Git", "终端", "开发工具"], keywords: ["效率", "命令行"] },
  { id: "pocketbase/pocketbase", description: "一个文件即可运行的后端，内置数据库与身份验证。", language: "Go", topics: ["后端", "数据库", "自托管"], keywords: ["开发工具", "独立开发", "全栈"] },
  { id: "microsoft/markitdown", description: "把文档、表格和演示文稿转换成 Markdown，让资料更容易整理。", language: "Python", topics: ["Markdown", "文档", "数据处理"], keywords: ["知识库", "效率", "资料", "开发工具"] },
  { id: "immich-app/immich", description: "将照片和视频保存在自己的服务器，整理属于自己的影像记忆。", language: "TypeScript", topics: ["相册", "自托管", "照片"], keywords: ["隐私", "备份", "摄影"] },
];

// Positions leave the middle clear for the search form. Motion stays local to each idea.
export const inspirations = [
  { label: "AI Agent", query: "AI Agent", x: 12, y: 10, kind: "topic", tone: "featured" },
  { label: "想找一个 Notion 替代品", query: "笔记", x: 36, y: 17, kind: "idea", tone: "normal" },
  { label: "Python", query: "Python", x: 62, y: 9, kind: "topic", tone: "quiet" },
  { label: "把照片留在自己手里", query: "相册", x: 85, y: 18, kind: "idea", tone: "normal" },
  { label: "搭建自己的知识库", query: "知识库", x: 10, y: 31, kind: "idea", tone: "quiet" },
  { label: "终端也可以很好用", query: "终端", x: 32, y: 30, kind: "idea", tone: "quiet" },
  { label: "在本地运行一个大模型", query: "本地部署", x: 59, y: 27, kind: "idea", tone: "featured" },
  { label: "UI 灵感", query: "UI", x: 81, y: 34, kind: "topic", tone: "quiet" },
  { label: "自托管", query: "自托管", x: 11, y: 51, kind: "topic", tone: "featured" },
  { label: "让工作流自己跑起来", query: "自动化", x: 89, y: 54, kind: "idea", tone: "normal" },
  { label: "整理散落的文档", query: "文档", x: 9, y: 72, kind: "idea", tone: "quiet" },
  { label: "一块开源白板", query: "白板", x: 30, y: 73, kind: "topic", tone: "normal" },
  { label: "让 AI 接手重复工作", query: "AI Agent", x: 55, y: 74, kind: "idea", tone: "quiet" },
  { label: "轻量后端", query: "后端", x: 80, y: 73, kind: "topic", tone: "featured" },
  { label: "给开发环境减减负", query: "包管理", x: 18, y: 89, kind: "idea", tone: "normal" },
  { label: "Markdown", query: "Markdown", x: 43, y: 91, kind: "topic", tone: "quiet" },
  { label: "用开源搭建个人空间", query: "自托管", x: 67, y: 88, kind: "idea", tone: "normal" },
  { label: "开发工具", query: "开发工具", x: 91, y: 90, kind: "topic", tone: "quiet" },
] as const;

export function findSearchProjects(query: string): readonly SearchProject[] {
  const terms = query.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean);
  if (!terms.length) return [];
  return searchProjects.filter(project => {
    const text = [project.id, project.description, project.language, ...project.topics, ...project.keywords].join(" ").toLocaleLowerCase();
    return terms.every(term => text.includes(term));
  });
}
