package notify

import (
	"fmt"
	"strings"
)

// Audit action values. They match core/audit and the sys_audit_log comment;
// RESTORE/COMPLETE cover future backup restore events without special-casing
// the poller.
const (
	ActionCreate    = "CREATE"
	ActionUpdate    = "UPDATE"
	ActionDelete    = "DELETE"
	ActionSubmit    = "SUBMIT"
	ActionApprove   = "APPROVE"
	ActionUnapprove = "UNAPPROVE"
	ActionVoid      = "VOID"
	ActionRestore   = "RESTORE"
	ActionComplete  = "COMPLETE"
	ActionPrint     = "PRINT"
	ActionExport    = "EXPORT"
	ActionLogin     = "LOGIN"
	ActionLogout    = "LOGOUT"
)

var actionLabels = map[string]string{
	ActionCreate:    "已创建",
	ActionUpdate:    "已更新",
	ActionDelete:    "已删除",
	ActionSubmit:    "已提交",
	ActionApprove:   "已审核",
	ActionUnapprove: "已反审核",
	ActionVoid:      "已作废",
	ActionRestore:   "已恢复",
	ActionComplete:  "已完成",
	ActionPrint:     "已打印",
	ActionExport:    "已导出",
	ActionLogin:     "登录",
	ActionLogout:    "退出",
}

// EventDef is one catalogue entry: the readable label and default text used
// when no tenant override exists.
type EventDef struct {
	Key                     string
	EntityType              string
	Action                  string
	EntityLabel             string
	Label                   string
	Description             string
	TitleTemplate           string
	BodyTemplate            string
	Severity                string
	DefaultRecordEnabled    bool
	DefaultBroadcastEnabled bool
	DefaultRecipients       Recipients
	DefaultChannels         []string
}

type entitySpec struct {
	EntityType       string
	Label            string
	Actions          []string
	TitleTemplate    string
	BodyTemplate     string
	BroadcastActions map[string]bool
	Severity         map[string]string
	LinkPrefix       string
}

var docActions = []string{
	ActionCreate, ActionUpdate, ActionSubmit, ActionApprove,
	ActionUnapprove, ActionVoid, ActionDelete,
}

var masterDataActions = []string{ActionCreate, ActionUpdate, ActionDelete}

// entitySpecs is the static catalogue. Unknown entity types still flow through
// the poller with a generic, readable label.
var entitySpecs = []entitySpec{
	{
		EntityType: "biz_document", Label: "单据",
		Actions:          docActions,
		TitleTemplate:    "{{doc_type_label}}{{action_label}}",
		BodyTemplate:     "单号：{{doc_no}}；往来单位：{{partner_name}}；金额：{{total_amount}}；操作人：{{actor_name}}",
		BroadcastActions: map[string]bool{ActionApprove: true},
		Severity: map[string]string{
			ActionApprove: SeveritySuccess, ActionUnapprove: SeverityWarning,
			ActionVoid: SeverityWarning, ActionDelete: SeverityWarning,
		},
	},
	{
		EntityType: "fin_payment", Label: "收付款单",
		Actions:       docActions,
		TitleTemplate: "{{entity_label}}{{action_label}}",
		BodyTemplate:  "单号：{{doc_no}}；往来单位：{{partner_name}}；金额：{{amount}}；操作人：{{actor_name}}",
		Severity: map[string]string{
			ActionApprove: SeveritySuccess, ActionUnapprove: SeverityWarning,
			ActionVoid: SeverityWarning, ActionDelete: SeverityWarning,
		},
	},
	{
		EntityType: "fin_account", Label: "资金账户", Actions: masterDataActions,
		BodyTemplate: "账户：{{name}}；操作人：{{actor_name}}",
		Severity:     map[string]string{ActionDelete: SeverityWarning},
	},
	{
		EntityType: "fin_account_adjustment", Label: "资金账户调整",
		Actions:      []string{ActionCreate},
		BodyTemplate: "资金账户余额已调整；金额：{{amount}}；操作人：{{actor_name}}",
		Severity:     map[string]string{ActionCreate: SeverityWarning},
	},
	{
		EntityType: "biz_partner_statement", Label: "往来对账单",
		Actions:      []string{ActionCreate, ActionUpdate, ActionApprove},
		BodyTemplate: "对账期间：{{period}}；往来单位：{{partner_name}}；期末余额：{{closing_balance}}；操作人：{{actor_name}}",
		Severity:     map[string]string{ActionApprove: SeveritySuccess},
	},
	{
		EntityType: "mfg_bom", Label: "BOM",
		Actions:       []string{ActionCreate, ActionUpdate, ActionDelete},
		TitleTemplate: "BOM{{action_label}}",
		BodyTemplate:  "商品：{{product_name}}；版本：{{version_no}}；操作人：{{actor_name}}",
		Severity:      map[string]string{ActionDelete: SeverityWarning},
	},
	{
		EntityType: "mfg_work_order", Label: "工作单",
		Actions: []string{
			ActionCreate, ActionUpdate, ActionDelete,
			"RELEASE", "START", "CLOSE", "ISSUE", "RETURN", "COMPLETE",
		},
		TitleTemplate: "工作单{{action_label}}",
		BodyTemplate:  "单号：{{doc_no}}；成品：{{product_name}}；数量：{{planned_qty}}；状态：{{status}}；操作人：{{actor_name}}",
		Severity: map[string]string{
			"COMPLETE": SeveritySuccess, ActionDelete: SeverityWarning, "CLOSE": SeverityWarning,
		},
	},
	{
		EntityType: "md_product", Label: "商品", Actions: masterDataActions,
		BodyTemplate: "商品：{{name}}（{{code}}）；操作人：{{actor_name}}",
		Severity:     map[string]string{ActionDelete: SeverityWarning},
		LinkPrefix:   "/products/",
	},
	{
		EntityType: "md_partner", Label: "客户/供应商", Actions: masterDataActions,
		BodyTemplate: "往来单位：{{name}}（{{code}}）；操作人：{{actor_name}}",
		Severity:     map[string]string{ActionDelete: SeverityWarning},
	},
	{
		EntityType: "md_warehouse", Label: "仓库", Actions: masterDataActions,
		BodyTemplate: "仓库：{{name}}（{{code}}）；操作人：{{actor_name}}",
		Severity:     map[string]string{ActionDelete: SeverityWarning},
	},
	{
		EntityType: "md_unit", Label: "计量单位", Actions: masterDataActions,
		BodyTemplate: "单位：{{name}}；操作人：{{actor_name}}",
		Severity:     map[string]string{ActionDelete: SeverityWarning},
	},
	{
		EntityType: "md_category", Label: "商品分类", Actions: masterDataActions,
		BodyTemplate: "分类：{{name}}；操作人：{{actor_name}}",
		Severity:     map[string]string{ActionDelete: SeverityWarning},
	},
	{
		EntityType: "md_partner_price", Label: "客户专属价", Actions: masterDataActions,
		BodyTemplate: "客户专属价已维护；操作人：{{actor_name}}",
	},
	{
		EntityType: "doc_template", Label: "打印模板", Actions: masterDataActions,
		BodyTemplate: "模板：{{name}}；操作人：{{actor_name}}",
	},
	{
		EntityType: "doc_template_binding", Label: "打印模板绑定", Actions: masterDataActions,
		BodyTemplate: "模板绑定已更新；操作人：{{actor_name}}",
	},
	{
		EntityType: "doc_terms", Label: "合同条款", Actions: masterDataActions,
		BodyTemplate: "条款：{{name}}；操作人：{{actor_name}}",
	},
	{
		EntityType: "sys_company_profile", Label: "公司信息",
		Actions:      []string{ActionUpdate, ActionCreate},
		BodyTemplate: "公司信息已更新；操作人：{{actor_name}}",
	},
	{
		EntityType: "sys_company_asset", Label: "公司图片", Actions: masterDataActions,
		BodyTemplate: "公司图片：{{name}}；操作人：{{actor_name}}",
	},
	{
		EntityType: "sys_user", Label: "用户", Actions: masterDataActions,
		BodyTemplate: "用户：{{display_name}}（{{login_name}}）；操作人：{{actor_name}}",
		Severity:     map[string]string{ActionDelete: SeverityWarning},
	},
	{
		EntityType: "sys_role", Label: "角色", Actions: masterDataActions,
		BodyTemplate: "角色：{{name}}；操作人：{{actor_name}}",
		Severity:     map[string]string{ActionDelete: SeverityWarning},
	},
	{
		EntityType: "sys_backup_run", Label: "数据备份任务",
		Actions:      []string{ActionCreate, ActionUpdate, ActionComplete, ActionRestore},
		BodyTemplate: "备份任务：{{status}}；归档：{{archive_name}}；操作人：{{actor_name}}",
		BroadcastActions: map[string]bool{
			ActionCreate: true, ActionComplete: true, ActionRestore: true,
		},
		Severity: map[string]string{
			ActionComplete: SeveritySuccess, ActionRestore: SeverityWarning,
		},
	},
	{
		EntityType: "sys_backup_archive", Label: "数据备份归档",
		Actions:          []string{ActionCreate, ActionDelete, ActionRestore, ActionComplete},
		BodyTemplate:     "归档：{{name}}；大小：{{size_bytes}} 字节；操作人：{{actor_name}}",
		BroadcastActions: map[string]bool{ActionCreate: true, ActionComplete: true, ActionRestore: true},
		Severity:         map[string]string{ActionComplete: SeveritySuccess, ActionRestore: SeverityWarning, ActionDelete: SeverityWarning},
	},
}

var (
	catalogByKey  = map[string]EventDef{}
	catalogOrder  []EventDef
	entityLabels  = map[string]string{}
	entitySpecsBy = map[string]entitySpec{}
)

func init() {
	for _, spec := range entitySpecs {
		entityLabels[spec.EntityType] = spec.Label
		entitySpecsBy[spec.EntityType] = spec
		for _, action := range spec.Actions {
			def := buildEventDef(spec, action)
			if _, exists := catalogByKey[def.Key]; exists {
				continue
			}
			catalogByKey[def.Key] = def
			catalogOrder = append(catalogOrder, def)
		}
	}
}

func buildEventDef(spec entitySpec, action string) EventDef {
	title := spec.TitleTemplate
	if title == "" {
		title = "{{entity_label}}{{action_label}}"
	}
	severity := spec.Severity[action]
	if severity == "" {
		severity = SeverityInfo
	}
	broadcast := spec.BroadcastActions[action]
	def := EventDef{
		Key:                     EventKey(spec.EntityType, action),
		EntityType:              spec.EntityType,
		Action:                  action,
		EntityLabel:             spec.Label,
		Label:                   spec.Label + actionLabel(action),
		Description:             fmt.Sprintf("%s%s时触发", spec.Label, actionLabel(action)),
		TitleTemplate:           title,
		BodyTemplate:            spec.BodyTemplate,
		Severity:                severity,
		DefaultRecordEnabled:    true,
		DefaultBroadcastEnabled: broadcast,
		DefaultChannels:         []string{DefaultChannelCode},
	}
	if broadcast {
		def.DefaultRecipients = Recipients{All: true}
	}
	return def
}

// EventKey maps an audit entity/action pair to entity_type.ACTION.
func EventKey(entityType, action string) string {
	return strings.TrimSpace(entityType) + "." + strings.ToUpper(strings.TrimSpace(action))
}

func splitEventKey(key string) (entityType, action string, ok bool) {
	key = strings.TrimSpace(key)
	i := strings.LastIndex(key, ".")
	if i <= 0 || i == len(key)-1 {
		return "", "", false
	}
	return key[:i], strings.ToUpper(key[i+1:]), true
}

// Catalog returns the known catalogue in stable order.
func Catalog() []EventDef {
	out := make([]EventDef, len(catalogOrder))
	copy(out, catalogOrder)
	for i := range out {
		out[i].DefaultChannels = append([]string(nil), out[i].DefaultChannels...)
	}
	return out
}

// CatalogKeys returns every known event key.
func CatalogKeys() []string {
	out := make([]string, 0, len(catalogOrder))
	for _, def := range catalogOrder {
		out = append(out, def.Key)
	}
	return out
}

// LookupEvent returns the catalogue definition or a readable generic one for
// an unknown entity/action.
func LookupEvent(entityType, action string) EventDef {
	entityType = strings.TrimSpace(entityType)
	action = strings.ToUpper(strings.TrimSpace(action))
	key := EventKey(entityType, action)
	if def, ok := catalogByKey[key]; ok {
		return cloneEventDef(def)
	}
	entityLabel := EntityLabel(entityType)
	label := entityLabel + actionLabel(action)
	return EventDef{
		Key:                     key,
		EntityType:              entityType,
		Action:                  action,
		EntityLabel:             entityLabel,
		Label:                   label,
		Description:             fmt.Sprintf("%s%s时触发", entityLabel, actionLabel(action)),
		TitleTemplate:           "{{entity_label}}{{action_label}}",
		BodyTemplate:            "{{entity_label}}（ID {{entity_id}}）；操作人：{{actor_name}}",
		Severity:                SeverityInfo,
		DefaultRecordEnabled:    true,
		DefaultBroadcastEnabled: false,
		DefaultChannels:         []string{DefaultChannelCode},
	}
}

// LookupEventKey is LookupEvent for a stored key.
func LookupEventKey(key string) EventDef {
	entityType, action, ok := splitEventKey(key)
	if !ok {
		key = strings.TrimSpace(key)
		return EventDef{
			Key: key, EntityType: key, Action: key,
			EntityLabel: key, Label: key, Description: key,
			TitleTemplate: "{{entity_label}}", BodyTemplate: "{{entity_label}}",
			Severity: SeverityInfo, DefaultRecordEnabled: true,
			DefaultChannels: []string{DefaultChannelCode},
		}
	}
	return LookupEvent(entityType, action)
}

// IsKnownEvent reports whether key is in the static catalogue.
func IsKnownEvent(key string) bool {
	_, ok := catalogByKey[strings.TrimSpace(key)]
	return ok
}

// EntityLabel returns the Chinese label for a known entity, or a readable
// fallback for unknown ones.
func EntityLabel(entityType string) string {
	entityType = strings.TrimSpace(entityType)
	if label, ok := entityLabels[entityType]; ok {
		return label
	}
	if entityType == "" {
		return "未知对象"
	}
	return "业务对象（" + entityType + "）"
}

func actionLabel(action string) string {
	if label, ok := actionLabels[strings.ToUpper(strings.TrimSpace(action))]; ok {
		return label
	}
	action = strings.TrimSpace(action)
	if action == "" {
		return "已变更"
	}
	return "（" + action + "）"
}

// DefaultRuleFor returns the behaviour used when the tenant has no override.
func DefaultRuleFor(key string) Rule {
	def := LookupEventKey(key)
	return Rule{
		EventKey:         def.Key,
		RecordEnabled:    def.DefaultRecordEnabled,
		BroadcastEnabled: def.DefaultBroadcastEnabled,
		Recipients:       def.DefaultRecipients,
		Channels:         append([]string(nil), def.DefaultChannels...),
		TitleTemplate:    def.TitleTemplate,
		BodyTemplate:     def.BodyTemplate,
		Severity:         def.Severity,
	}
}

// DocumentLink returns the client detail route for a business document. The
// generic /documents/<id> path does not exist: the editor route is
// /documents/<doc_type>/<id>, and production documents use a dedicated route.
func DocumentLink(payload map[string]any, entityID int64) string {
	if entityID <= 0 {
		return ""
	}
	docType := ""
	if raw, ok := payload["doc_type"]; ok {
		if value, ok := raw.(string); ok {
			docType = strings.ToUpper(strings.TrimSpace(value))
		}
	}
	if docType == "" {
		return ""
	}
	id := idString(entityID)
	switch docType {
	case "PRODUCTION_ISSUE", "PRODUCTION_RETURN", "PRODUCTION_RECEIPT":
		return "/documents/production/" + id + "?doc_type=" + docType
	default:
		return "/documents/" + docType + "/" + id
	}
}

// LinkFor returns the client deep link for a recorded entity.
func LinkFor(entityType string, entityID int64) string {
	if entityID <= 0 {
		return ""
	}
	spec, ok := entitySpecsBy[strings.TrimSpace(entityType)]
	if !ok || spec.LinkPrefix == "" {
		return ""
	}
	return spec.LinkPrefix + idString(entityID)
}

func cloneEventDef(def EventDef) EventDef {
	def.DefaultChannels = append([]string(nil), def.DefaultChannels...)
	return def
}
