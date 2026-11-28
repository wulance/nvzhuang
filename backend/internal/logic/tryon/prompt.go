// Package tryon 换装提示词模板，针对不同模型优化
package tryon

// BuildGPTSafety 构建 GPT-Image 专用的高保真锁脸 + 零改款虚拟试衣提示词
func BuildGPTSafety(lang string) string {
	// GPT-Image 在 /images/edits 模式下对英文精确编辑指令的服装与五官还原度更稳定
	return gptSafetyEnPrompt
}

// BuildGPT 构建 GPT-Image 的提示词（默认指向安全防封控模板）
func BuildGPT(lang string) string {
	return BuildGPTSafety(lang)
}

// BuildGemini 构建 Gemini（Nano Banana 2）图像模型的提示词（保留原提示词）
func BuildGemini(lang string) string {
	// Gemini 对中英文都支持良好，但换装任务英文指令更稳定
	return enPrompt
}

// BuildDefault 通用/其他模型（如豆包等）提示词（保留原提示词）
func BuildDefault(lang string) string {
	if lang == "zh" {
		return zhPrompt
	}
	return enPrompt
}

// gptSafetyEnPrompt GPT-Image 专用英文高保真锁脸 + 零改款换装提示词
const gptSafetyEnPrompt = `Task: High-fidelity commercial fashion virtual try-on photo editing. Dress the EXACT person from Image 1 in the EXACT outfit from Image 2.

Strict Requirements:
1. Exact Identity Lock (Highest Priority): The person MUST be the exact same individual from Image 1. Preserve her exact facial geometry, eyes, eyebrows, nose, lips, jawline, facial proportions, skin tone, age, hairstyle, hair color, and natural expression faithfully. Do NOT replace or alter her face.
2. Zero-Redesign Wardrobe Lock (Highest Priority): Transfer the EXACT garment and accessories from Image 2 onto the person with 1:1 fidelity. Preserve the exact neckline, collar, sleeve length, hem/skirt/pant length, cut, silhouette, fit, colors, fabric texture, weave/lace/pleats, print patterns, buttons, and accessories. Do NOT redesign, simplify, cover up, lengthen, shorten, or add/remove extra layers or items.
3. Natural Fit & Drape: The clothing must drape naturally on her body contours with realistic fabric folds, shadows, and highlights matching natural studio lighting.
4. Photographic Realism: Clean neutral fashion editorial background, natural skin texture, crisp garment details, high-resolution photorealistic photograph.

Output: ONLY the final dressed-up photograph.`

// gptSafetyZhPrompt GPT-Image 专用中文强锁脸 + 防封控安全提示词
const gptSafetyZhPrompt = `任务：高保真虚拟试衣图像编辑。让第一张图片中的同一位人物完整穿上第二张图片中的服装。

严格要求：
1. 严格锁定人物身份（最高优先级）：生成的人物必须是第一张图中的同一个人，忠实锁定其五官轮廓、脸型、眼型、鼻型、唇形、肤色、年龄感、自然神态与原始发型发色，严禁换脸或替换成通用网红脸/模特脸。
2. 服装精准迁移：仅替换人物身上的穿着，完整穿上第二张图展示的服装与配饰，精准还原服装颜色、面料质感、花纹、领型、袖长与廓形剪裁，自然贴合身形并呈现真实褶皱。
3. 安全与合规：采用高端商业时尚型录标准，穿着完整端庄，标准合身剪裁，自然端正站姿，避免过度露肤。
4. 真实质感：保留自然真实的皮肤纹理与柔和光线，简洁干净背景，逼真摄影画质。

输出：仅输出最终的完整着装照片。`

// enPrompt 英文提示词（主用，效果最稳定）
const enPrompt = `You are a professional fashion virtual try-on assistant.

Task: Dress the person in the first image wearing the garment in the second image, and output a single photorealistic full-body or half-body photo.

Strict requirements:
1. Keep the person's identity EXACTLY the same: same face, same facial features, same skin tone, same hairstyle, same body type and proportions. Do not change who they are.
2. Keep the person's original pose, body angle and orientation as much as possible; only adjust the arms/limbs if strictly needed to fit the garment naturally.
3. Put the exact garment from the second image onto the person: preserve its color, fabric texture, pattern, neckline, sleeve length, hem length and silhouette faithfully. Do not redesign or simplify the garment.
4. The garment must drape naturally on the body, follow the body contours, and cast realistic folds, shadows and highlights consistent with the original lighting.
5. Keep the original background, lighting and overall mood of the person's photo.
6. Photorealistic, high detail, professional fashion editorial quality, 8k, natural skin texture.

Output: ONLY the final dressed-up photograph, nothing else.`

// zhPrompt 中文提示词（备用）
const zhPrompt = `你是一名专业的时尚虚拟试衣助手。

任务：让第一张图片中的人物穿上第二张图片中的服装，输出一张逼真的全身或半身照片。

严格要求：
1. 人物身份必须完全一致：相同的脸、五官、肤色、发型、身材比例。不得改变人物是谁。
2. 尽量保持人物原有的姿势、身体角度和朝向；仅在必要时微调手臂/肢体以自然贴合服装。
3. 将第二张图中的服装原样穿到人物身上：忠实保留其颜色、面料质感、图案、领型、袖长、下摆长度和廓形。不得重新设计或简化服装。
4. 服装必须自然垂坠贴合身体曲线，并根据原始光照产生真实的褶皱、阴影和高光。
5. 保留人物照片原有的背景、光线和整体氛围。
6. 逼真、高细节、专业时尚大片质感、8k、自然皮肤纹理。

输出：仅输出最终的换装照片，不要其他内容。`
