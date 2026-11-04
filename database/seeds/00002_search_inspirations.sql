-- Match the existing four marquee rows. Never overwrite editorial changes.
INSERT INTO search_inspirations (slug, label, search_query, lane, position, is_highlighted) VALUES
    ('ai-repetitive-work', '让 AI 帮我处理重复工作', 'AI Agent', 1, 0, true),
    ('open-source-whiteboard', '一块开源白板', '白板', 1, 1, false),
    ('python-tools', 'Python 的新工具', 'Python', 1, 2, false),
    ('personal-photo-library', '把照片留在自己手里', '相册', 1, 3, false),
    ('small-project', '从一个小项目开始', '独立开发', 1, 4, false),
    ('personal-knowledge-base', '搭建自己的知识库', '知识库', 2, 0, false),
    ('terminal-tools', '命令行也可以很顺手', '终端', 2, 1, true),
    ('ui-inspiration', '为下个作品找些 UI 灵感', 'UI', 2, 2, false),
    ('local-language-model', '本地运行一个大模型', '本地运行大模型', 2, 3, false),
    ('document-organization', '整理散落的文档', 'Markdown', 2, 4, false),
    ('workflow-automation', '让工作流自己跑起来', '自动化', 3, 0, false),
    ('lightweight-backend', '找一个轻量后端', '后端', 3, 1, false),
    ('capture-ideas', '记下刚刚闪过的想法', '笔记', 3, 2, true),
    ('developer-tools', '值得试试的开发工具', '开发工具', 3, 3, false),
    ('self-hosted-data', '把数据放在自己的服务器', '自托管', 3, 4, false),
    ('visualize-processes', '画出脑海里的流程', '可视化', 4, 0, false),
    ('explore-ai-agents', '探索 AI Agent', 'AI Agent', 4, 1, false),
    ('package-management', '给开发环境减减负', '包管理', 4, 2, false),
    ('personal-open-source-space', '用开源搭建个人空间', '自托管', 4, 3, true),
    ('collaboration', '和朋友一起做点东西', '协作', 4, 4, false)
ON CONFLICT (slug) DO NOTHING;
