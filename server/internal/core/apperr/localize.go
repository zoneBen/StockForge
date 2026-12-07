package apperr

import (
	"strings"
	"unicode"
)

// Chinese returns a user-facing Chinese message for an error. It is the
// current locale implementation behind the i18n seam: clients read
// message_zh together with the stable code/message_key, so another locale can
// be added later without changing business call sites or transport shapes.
//
// Messages that already contain Han characters pass through unchanged. Known
// English business messages are translated exactly or by prefix; everything
// else falls back to a clear generic message for the error code.
func Chinese(code Code, message string) string {
	if containsHan(message) {
		return message
	}
	trimmed := strings.TrimSpace(message)
	if translated, ok := exactMessages[trimmed]; ok {
		return translated
	}
	for prefix, translated := range prefixMessages {
		if strings.HasPrefix(trimmed, prefix) {
			return translated + strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
		}
	}
	if generic, ok := genericMessages[code]; ok {
		return generic
	}
	return genericMessages[CodeInternal]
}

// MessageKey is the stable i18n lookup key. The code is stable; callers can
// add a reason suffix later without breaking current clients.
func MessageKey(code Code) string { return string(code) }

func containsHan(value string) bool {
	for _, r := range value {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// exactMessages covers the most common state/permission errors shown directly
// to users. Keep entries short and actionable in Chinese.
var exactMessages = map[string]string{
	"internal server error":   "服务器处理失败，请稍后重试",
	"authentication required": "请先登录",
	"missing permission":      "缺少执行该操作的权限",
	"document has downstream documents; unapprove or void them first":                       "单据已被下游单据或生产工单使用，请先处理下游单据",
	"document has downstream documents or consumed inventory; unapprove or void them first": "单据已被下游单据、生产工单或库存出库使用，请先处理下游业务",
	"document has finance allocations; unapprove or void the payment first":                 "单据已有资金核销，请先处理相关收付款",
	"document inventory has no posting cycle; rebuild balances before reversing":            "该单据的库存流水缺少过账批次，无法安全反审核",
	"insufficient stock":                                  "库存不足，请检查所选仓库和商品数量",
	"version conflict":                                    "单据已被其他操作修改，请刷新后重试",
	"renderer is unavailable":                             "打印渲染服务不可用，请联系管理员检查浏览器或渲染器配置",
	"statement not found":                                 "未找到对账单",
	"document not found":                                  "未找到单据",
	"unit not found":                                      "未找到计量单位",
	"parent category not found":                           "未找到上级分类",
	"unit name already exists":                            "单位名称已存在",
	"category already exists":                             "分类名称已存在",
	"name is required":                                    "请填写名称",
	"doc_date is required":                                "请选择业务日期",
	"warehouse_id is required":                            "请选择仓库",
	"lines are required":                                  "请至少添加一行明细",
	"amount must be > 0":                                  "金额必须大于 0",
	"quantity must be > 0":                                "数量必须大于 0",
	"copies must be between 1 and 99":                     "打印份数必须在 1 到 99 之间",
	"template is not active":                              "打印模板已停用，请先启用",
	"no active print template":                            "没有可用的打印模板，请先在打印设置中启用",
	"quantity exceeds the remaining source quantity":      "数量超过源单剩余可处理数量",
	"allocations contains a duplicate bill_id":            "同一账单不能重复核销",
	"allocated amount must not exceed the payment amount": "核销金额不能超过收付款金额",
	"allocation amount must be > 0":                       "核销金额必须大于 0",
}

// prefixMessages handles dynamic details such as permission codes. The
// original suffix (usually an identifier) is appended after the translation.
var prefixMessages = map[string]string{
	"missing permission: ":                "缺少权限：",
	"unsupported doc_type: ":              "不支持的单据类型：",
	"unsupported document type: ":         "不支持的单据类型：",
	"doc_id does not belong to doc_type ": "单据与所选类型不匹配：",
	"unknown image variable ":             "未知的图片变量：",
	"unknown table field ":                "未知的表格字段：",
	"table source ":                       "不支持的表格数据源：",
	"image source ":                       "不支持的图片来源：",
	"cannot encode ":                      "无法生成：",
	"barcode content is empty":            "条形码内容为空",
	"qrcode content is empty":             "二维码内容为空",
}

// genericMessages guarantees a Chinese message even for an untranslated
// business message. Field-level details still point at the offending input.
var genericMessages = map[Code]string{
	CodeValidation:               "输入内容有误，请检查填写内容后重试",
	CodeUnauthorized:             "登录已过期，请重新登录",
	CodeForbidden:                "没有执行该操作的权限",
	CodeNotFound:                 "未找到相关数据",
	CodeConflict:                 "操作冲突，请刷新后重试",
	CodeVersionConflict:          "单据已被其他操作修改，请刷新后重试",
	CodeInsufficientStock:        "库存不足，请检查所选仓库和商品数量",
	CodeInvalidState:             "当前单据状态不允许此操作，请刷新后重试",
	CodeRateLimited:              "操作过于频繁，请稍后再试",
	CodeInternal:                 "服务器处理失败，请稍后重试",
	CodePrintRendererUnavailable: "打印渲染服务不可用，请联系管理员检查浏览器或渲染器配置",
	CodeLicenseRequired:          "请先在系统设置中导入授权文件",
	CodeLicenseExpired:           "软件授权已过期，请导入新的授权文件",
	CodeLicenseNotYetValid:       "软件授权尚未生效，请检查服务器时间或授权文件",
	CodeLicenseMachineMismatch:   "授权文件与当前服务器机器码不匹配，请重新申请授权",
	CodeLicenseInvalid:           "授权文件无效，请检查文件是否完整",
	CodeClientIDRequired:         "客户端未携带唯一标识，无法建立连接",
	CodeClientPending:            "该客户端尚未授信，请管理员在授权管理中授信",
	CodeClientBlocked:            "该客户端已被移除或拉黑，无法访问",
	CodeClientLimitReached:       "客户端数量已达到授权上限",
	CodeSingleMachineOnly:        "当前为单机版授权，仅允许在服务器本机访问",
	CodeMobileNotLicensed:        "当前授权未开通手机 APP，无法连接",
}
