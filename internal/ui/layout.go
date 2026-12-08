package ui

// 视觉常量。集中维护，避免散落在各视图里。
const (
	// contentMaxWidth 限制阅读宽度：窗口再宽内容也不拉满，
	// 保证每行 45-50 个中文字符的舒适阅读区间。
	contentMaxWidth float32 = 560
	// contentMaxWidthWide 是大窗下的正文宽度。
	// 窗口够宽时多给一点，但不越过一屏阅读的舒适上限。
	contentMaxWidthWide float32 = 640
	// wideWindowWidth 是切到大窗布局的阈值。
	// 低于它时正文 560 仍能留出足够边距，再宽就该用宽版。
	wideWindowWidth float32 = 1200

	// bodyFontSize 是正文字号。
	bodyFontSize float32 = 15
	// metaFontSize 是元信息、工具行与按钮字号。
	metaFontSize float32 = 13
	// hintFontSize 是辅助说明字号。
	hintFontSize float32 = 12

	// messageGap 是消息之间的垂直间距。
	messageGap float32 = 26
	// chatTopInset 是消息流顶部留白：第一条消息不能贴着标题栏的分隔线。
	chatTopInset float32 = 16

	// titleBarHeight 是标题栏高度。
	titleBarHeight float32 = 60
	// sidebarWidth 是多会话侧边栏宽度。
	sidebarWidth float32 = 208
	// sidebarWidthWide 是大窗下的侧边栏宽度。
	// 会话标题在 208 下截断得早，宽屏多给一点能看到完整标题。
	sidebarWidthWide float32 = 256

	// petSize 是标题栏里宠物的大小。
	petSize float32 = 34
	// petSizeEmpty 是空状态里宠物的大小。
	petSizeEmpty float32 = 84

	// composerHeight 是输入卡片高度：足够厚实，但不占满屏幕。
	composerHeight float32 = 60
	// composerRadius 是输入卡片圆角。
	composerRadius float32 = 18
	// sendSize 是发送按钮直径。
	sendSize float32 = 34
	// sendInset 是按钮相对卡片边缘的内缩。
	sendInset float32 = 13
)

// userBubbleWidth 是用户消息块的最大宽度占内容区的百分比。
//
// 78% 让长消息不会拉成细长条，同时保留与助手回复的位置差异。
const userBubbleWidth float32 = 78
