package tryon

import (
	"context"
	"encoding/base64"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"

	"backend/internal/imagevalidate"
	"backend/internal/store"
)

// DoTryon 执行换装：选择模型 → 构建提示词 → 调用生成 → 返回结果
func DoTryon(ctx context.Context, personB64, garmentB64, model, size, lang string) (resultB64, usedModel, usedPrompt string, err error) {
	return DoTryonWithClientConfig(ctx, personB64, garmentB64, model, size, lang, nil)
}

// DoTryonWithClientConfig 支持请求级临时模型配置。
// clientConfig 不会进入全局配置、缓存、数据库或日志。
func DoTryonWithClientConfig(ctx context.Context, personB64, garmentB64, model, size, lang string, clientConfig *ModelConfig) (resultB64, usedModel, usedPrompt string, err error) {
	// 参数校验
	if personB64 == "" {
		return "", "", "", gerror.New("人像照片不能为空")
	}
	if garmentB64 == "" {
		return "", "", "", gerror.New("服装图不能为空")
	}
	if err := decodeB64(personB64); err != nil {
		return "", "", "", gerror.New("人像照片 base64 格式错误")
	}
	if err := decodeB64(garmentB64); err != nil {
		return "", "", "", gerror.New("服装图 base64 格式错误")
	}
	return executeTryon(ctx, personB64, garmentB64, model, size, lang, "", clientConfig)
}

// DoTryonWithValidatedImages 使用已完成安全校验的图片结构执行换装
func DoTryonWithValidatedImages(ctx context.Context, personImg, garmentImg *imagevalidate.ValidatedImage, model, size, lang string, clientConfig *ModelConfig) (resultB64, usedModel, usedPrompt string, err error) {
	return DoTryonWithValidatedPose(ctx, personImg, garmentImg, model, size, lang, "", clientConfig)
}

// DoTryonWithValidatedPose accepts only a server-owned pose ID, never an injected prompt or path.
func DoTryonWithValidatedPose(ctx context.Context, personImg, garmentImg *imagevalidate.ValidatedImage, model, size, lang, poseID string, clientConfig *ModelConfig) (resultB64, usedModel, usedPrompt string, err error) {
	if poseID != "" && !ValidPoseID(poseID) {
		return "", "", "", gerror.New("写真姿势无效")
	}
	if personImg == nil || len(personImg.Data) == 0 {
		return "", "", "", gerror.New("人像照片不能为空")
	}
	if garmentImg == nil || len(garmentImg.Data) == 0 {
		return "", "", "", gerror.New("服装图不能为空")
	}

	personB64 := "data:" + personImg.MIME + ";base64," + base64.StdEncoding.EncodeToString(personImg.Data)
	garmentB64 := "data:" + garmentImg.MIME + ";base64," + base64.StdEncoding.EncodeToString(garmentImg.Data)
	return executeTryon(ctx, personB64, garmentB64, model, size, lang, poseID, clientConfig)
}

// executeTryon 统一的换装核心执行流程：模型选择 → 提示词构建 → 图像生成。
func executeTryon(ctx context.Context, personB64, garmentB64, model, size, lang, poseID string, clientConfig *ModelConfig) (resultB64, usedModel, usedPrompt string, err error) {
	if model == "" {
		if st := store.Global(); st != nil {
			if defModel, err := st.GetDefaultModel(ctx); err == nil && defModel != nil {
				model = defModel.Alias
			}
		}
		if model == "" {
			model = "gemini"
		}
	}

	var gen ImageGenerator
	if clientConfig != nil {
		gen, err = NewGeneratorFromClientConfig(clientConfig)
	} else {
		gen, err = NewGenerator(ctx, model)
	}
	if err != nil {
		return "", "", "", err
	}

	// 构建提示词：
	// 1. 若指定写真姿势，使用服务端内置姿势提示词；
	// 2. 若管理员在后台配置了全局自定义换装提示词，优先使用后台配置；
	// 3. 否则按模型类型选择默认高保真模板。
	var promptStr string
	if poseID != "" {
		promptStr = buildPortraitPrompt(poseID)
	} else {
		if st := store.Global(); st != nil {
			if settings, sErr := st.GetSettings(ctx); sErr == nil && settings != nil && strings.TrimSpace(settings.TryonPromptOverride) != "" {
				promptStr = strings.TrimSpace(settings.TryonPromptOverride)
			}
		}
		if promptStr == "" {
			isGemini := (clientConfig != nil && strings.EqualFold(clientConfig.Provider, "gemini")) || gen.Name() == "gemini"
			if isGPTImageModel(model, clientConfig, gen.Name()) {
				promptStr = BuildGPTSafety(lang)
			} else if isGemini {
				promptStr = BuildGemini(lang)
			} else {
				promptStr = BuildDefault(lang)
			}
		}
	}

	result, err := gen.Generate(ctx, personB64, garmentB64, promptStr, size)
	if err != nil {
		// 不记录原始错误：网络错误可能包含用户自定义 Base URL，供应商响应也可能含敏感信息。
		return "", "", "", gerror.Wrap(err, "换装生成失败，请稍后重试")
	}

	return result, gen.Name(), promptStr, nil
}

// DoRefineWithValidatedImages 基于当前换装结果图 + 可选原人像参考图，按用户追加指令进行多轮微调。
func DoRefineWithValidatedImages(ctx context.Context, baseImg, personImg *imagevalidate.ValidatedImage, instruction, model, size, lang string, clientConfig *ModelConfig) (resultB64, usedModel string, err error) {
	instruction = strings.TrimSpace(instruction)
	if instruction == "" {
		return "", "", gerror.New("修改指令不能为空")
	}
	if len(instruction) > 500 {
		return "", "", gerror.New("修改指令不能超过 500 个字符")
	}
	if baseImg == nil || len(baseImg.Data) == 0 {
		return "", "", gerror.New("当前结果图不能为空")
	}
	if model == "" {
		if st := store.Global(); st != nil {
			if defModel, err := st.GetDefaultModel(ctx); err == nil && defModel != nil {
				model = defModel.Alias
			}
		}
		if model == "" {
			model = "gemini"
		}
	}

	var gen ImageGenerator
	if clientConfig != nil {
		gen, err = NewGeneratorFromClientConfig(clientConfig)
	} else {
		gen, err = NewGenerator(ctx, model)
	}
	if err != nil {
		return "", "", err
	}

	baseB64 := "data:" + baseImg.MIME + ";base64," + base64.StdEncoding.EncodeToString(baseImg.Data)
	refB64 := baseB64
	refDesc := "Image 1 is the current dressed-up photograph to refine."
	if personImg != nil && len(personImg.Data) > 0 {
		refB64 = "data:" + personImg.MIME + ";base64," + base64.StdEncoding.EncodeToString(personImg.Data)
		refDesc = "Image 1 is the current dressed-up photograph to refine. Image 2 is the original person's face identity reference."
	}

	refinePrompt := "Task: Iterative high-fidelity virtual try-on photo refinement.\n" +
		refDesc + "\n\n" +
		"Strict Requirements:\n" +
		"1. Identity Lock: Strictly preserve the exact same person's facial features, eyes, nose, lips, skin tone, and hairstyle.\n" +
		"2. Targeted Edit Only: Apply ONLY the user's requested modification cleanly and naturally. Keep all other unaffected parts of the outfit, body proportions, and details consistent with Image 1.\n" +
		"3. User Modification Instruction: " + instruction + "\n\n" +
		"Output: ONLY the refined photorealistic photograph."

	result, err := gen.Generate(ctx, baseB64, refB64, refinePrompt, size)
	if err != nil {
		return "", "", gerror.Wrap(err, "图片微调失败，请稍后重试")
	}
	return result, gen.Name(), nil
}

// isGPTImageModel 判断当前请求是否使用 GPT-Image 系列模型
func isGPTImageModel(model string, clientConfig *ModelConfig, genName string) bool {
	check := func(s string) bool {
		lower := strings.ToLower(s)
		return strings.Contains(lower, "gpt-image") || strings.Contains(lower, "gpt_image")
	}
	if check(genName) || check(model) {
		return true
	}
	if clientConfig != nil && (check(clientConfig.Model) || check(clientConfig.Name)) {
		return true
	}
	return false
}
