import { searchProjects } from "@/features/search/data";
import { projectPresentation } from "@/features/projects/presentation";

type Resource = { title: string; description: string; href: string; label: string };
type ExampleContent = { overview: string; features: string[]; docs?: { title: string; href: string }; homepage?: string };

// Authored summaries for the UI preview, not fetched repository READMEs.
const content: Record<string, ExampleContent> = {
  "ollama/ollama": { overview: "Ollama 将模型的下载、管理和运行整合在一起，让你可以从自己的电脑开始探索大语言模型。它也提供本地 API，方便接入已有的应用和工具。", features: ["在本地管理和运行语言模型", "通过命令行快速开始对话", "使用 API 将模型接入自己的应用"], docs: { title: "Ollama 官方文档", href: "https://docs.ollama.com/" }, homepage: "https://ollama.com/" },
  "langgenius/dify": { overview: "Dify 提供可视化的 AI 应用开发界面，将提示词、知识库和工作流连接起来。可以从一个简单的对话应用开始，再逐步加入检索与自动化能力。", features: ["可视化编排 AI 工作流", "连接知识库，构建检索增强应用", "管理模型与应用的运行配置"], docs: { title: "Dify 官方文档", href: "https://docs.dify.ai/" }, homepage: "https://dify.ai/" },
  "browser-use/browser-use": { overview: "Browser Use 将浏览器操作开放给 AI Agent，让模型能够理解页面并完成多步任务。适合探索网页信息整理与重复操作的自动化。", features: ["让 Agent 理解网页内容", "将多步网页操作组织成任务", "通过 Python 接入自己的工作流"], docs: { title: "Browser Use 官方文档", href: "https://docs.browser-use.com/" }, homepage: "https://browser-use.com/" },
  "excalidraw/excalidraw": { overview: "Excalidraw 是一块手绘风格的虚拟白板。你可以用它梳理流程、画出系统结构，或者与同伴一起把还不成形的想法变得清晰。", features: ["使用手绘风格的图形表达想法", "实时协作与分享画布", "导出图像，或集成到自己的应用"], docs: { title: "Excalidraw 开发文档", href: "https://docs.excalidraw.com/" }, homepage: "https://excalidraw.com/" },
  "toeverything/affine": { overview: "AFFiNE 将文档与白板放进同一个工作空间。文字、图形与结构化信息可以一起组织，适合记录想法和搭建个人知识库。", features: ["在文档和白板之间切换", "组织笔记与知识内容", "探索自托管的个人工作空间"], homepage: "https://affine.pro/" },
  "appflowy-io/appflowy": { overview: "AppFlowy 提供开源的笔记与项目工作空间。可以用文档、任务和数据库组织日常工作，并根据需要探索自托管。", features: ["整理文档与笔记", "使用数据库组织任务和项目", "管理自己的工作空间与数据"], docs: { title: "AppFlowy 官方文档", href: "https://docs.appflowy.io/" }, homepage: "https://appflowy.com/" },
  "shadcn-ui/ui": { overview: "shadcn/ui 提供可以放进自己代码库的 UI 组件。你可以直接阅读和修改组件源码，以自己的设计系统为基础逐步组合界面。", features: ["将组件源码纳入自己的项目", "组合常用的界面与交互组件", "按自己的设计需求修改样式"], docs: { title: "shadcn/ui 官方文档", href: "https://ui.shadcn.com/docs" }, homepage: "https://ui.shadcn.com/" },
  "astral-sh/uv": { overview: "uv 将 Python 包管理、项目环境与工具运行集中在一个命令行工具中。用它可以为新项目准备环境，也可以简化已有项目的依赖管理。", features: ["管理 Python 项目和依赖", "创建并维护隔离环境", "运行 Python 工具与脚本"], docs: { title: "uv 官方文档", href: "https://docs.astral.sh/uv/" }, homepage: "https://astral.sh/" },
  "jesseduffield/lazygit": { overview: "Lazygit 在终端中提供直观的 Git 操作界面。分支、提交与改动可以集中查看，适合希望减少命令切换的开发者。", features: ["在终端中浏览分支与提交", "查看并暂存代码改动", "通过交互界面处理常用 Git 操作"] },
  "pocketbase/pocketbase": { overview: "PocketBase 将数据库、身份验证和管理界面整合到一个轻量的后端中。适合为原型或个人项目快速准备数据服务。", features: ["通过管理界面组织数据", "内置用户身份验证", "为应用提供数据访问接口"], docs: { title: "PocketBase 官方文档", href: "https://pocketbase.io/docs/" }, homepage: "https://pocketbase.io/" },
  "microsoft/markitdown": { overview: "MarkItDown 将不同格式的资料转换为 Markdown，方便后续阅读和文本处理。可以把它作为资料整理或知识库工作流中的一环。", features: ["将多种文档格式转换为 Markdown", "使用 Python 集成转换流程", "为后续检索和资料整理准备文本"] },
  "immich-app/immich": { overview: "Immich 是可以部署在自己服务器上的照片与视频管理工具。适合将影像集中保存，并通过网页与移动端整理和浏览。", features: ["集中管理个人照片与视频", "探索移动端备份与访问", "在自己的服务器上维护影像资料"], docs: { title: "Immich 官方文档", href: "https://docs.immich.app/" }, homepage: "https://immich.app/" },
};

export function isRepositoryPath(owner: string, repo: string): boolean {
  return /^[a-z\d][a-z\d-]{0,38}$/i.test(owner) && /^[\w.-]{1,100}$/.test(repo) && repo !== "." && repo !== "..";
}

export function getProjectDetail(owner: string, repo: string) {
  const requestedId = `${owner}/${repo}`;
  const example = searchProjects.find(project => project.id.toLowerCase() === requestedId.toLowerCase());
  const id = example?.id ?? requestedId;
  const [author, name] = id.split("/");
  const github = `https://github.com/${id}`;
  const readme = content[id.toLowerCase()] ?? null;
  const resources: Resource[] = [
    ...(readme?.docs ? [{ ...readme.docs, description: "从官方指南开始，了解安装、配置和使用方式。", label: "官方文档" }] : []),
    { title: "仓库 README", description: "阅读项目维护者提供的完整介绍和最新使用说明。", href: `${github}#readme`, label: "项目指南" },
    { title: "Issues 与问题交流", description: "查看已知问题、使用讨论和项目的改进方向。", href: `${github}/issues`, label: "社区交流" },
    { title: "参与开源贡献", description: "了解 Issue、Pull Request 和参与开源项目的基本流程。", href: "https://opensource.guide/zh-hans/how-to-contribute/", label: "入门资料" },
  ];
  const related = searchProjects.filter(project => project.id !== id && project.topics.some(topic => example?.topics.includes(topic))).slice(0, 3);

  return {
    ...projectPresentation(id, name), id, author, name, github,
    description: example?.description ?? "项目详情正在准备中，可先前往 GitHub 查看完整介绍。",
    language: example?.language ?? null,
    topics: example?.topics ?? [],
    readme, resources, related,
    cloneCommand: `git clone ${github}.git\ncd -- ${name}`,
  };
}

export type ProjectDetailData = ReturnType<typeof getProjectDetail>;
export const detailExamples = searchProjects.map(project => project.id);
