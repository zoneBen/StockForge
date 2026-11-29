package printing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/modules/identity"
)

// Built-in clause-library codes. Their content is seeded once per tenant and
// may be edited by users; the codes remain stable for template binding.
const (
	TermsSalesCode      = "BUILTIN_TERMS_SALES"
	TermsPurchaseCode   = "BUILTIN_TERMS_PURCHASE"
	TermsReturnCode     = "BUILTIN_TERMS_RETURN"
	TermsInventoryCode  = "BUILTIN_TERMS_INVENTORY"
	TermsProductionCode = "BUILTIN_TERMS_PRODUCTION"
	TermsStatementCode  = "BUILTIN_TERMS_STATEMENT"
)

type builtinTerms struct {
	Code    string
	Name    string
	Content string
}

func builtinTermsList() []builtinTerms {
	return []builtinTerms{
		{
			Code: TermsSalesCode,
			Name: "销售标准条款",
			Content: `一、供方按双方确认的交货日期交付货物，需方收货时应核对品名、规格、数量及外观。
二、需方应在收货后 7 日内完成验收；逾期未提出书面异议的，视为验收合格。
三、货款结算方式与账期以双方约定为准。逾期付款的，供方有权暂停后续供货。
四、因不可抗力导致不能履行的，双方应及时协商解决。
五、本条款经双方确认后生效。签订日期：{{doc.date}}，有效期至：{{doc.date+1m}}。`,
		},
		{
			Code: TermsPurchaseCode,
			Name: "采购标准条款",
			Content: `一、供方应保证货物质量符合国家标准及双方约定，并随货提供合格证明。
二、需方按实际到货数量验收，发现短缺、破损或质量问题的，应在 7 日内通知供方。
三、退货、换货及索赔按双方约定处理；未约定的，按相关法律法规执行。
四、本条款自 {{doc.date}} 起生效，有效至 {{doc.date+1m}}。`,
		},
		{
			Code: TermsReturnCode,
			Name: "退货通用条款",
			Content: `一、退货须经双方确认，货物应保持原包装、配件齐全。
二、退货原因、数量与金额以本单为准；退款或换货在验收后 7 日内处理。
三、本单为退货凭证，请妥善保管。日期：{{doc.date}}。`,
		},
		{
			Code: TermsInventoryCode,
			Name: "库存单据说明",
			Content: `一、本单据为库存变动凭证，审核后不可修改；如有错误，请通过反向单据或库存修正冲正。
二、请核对商品、规格、数量、仓库及批次信息，签字确认后生效。
三、单据日期：{{doc.date}}，打印日期：{{today}}。`,
		},
		{
			Code: TermsProductionCode,
			Name: "生产单据说明",
			Content: `一、领料、退料及完工数量以仓库实收和质检结果为准。
二、生产余料、不良品应在完工后 3 日内办理退料或报废手续。
三、本单经审核后生效，如有差异请在 {{doc.date+3d}} 前提出。`,
		},
		{
			Code: TermsStatementCode,
			Name: "对账标准条款",
			Content: `一、本对账单依据双方业务往来记录生成，仅供核对账目使用。
二、如对账单内容有异议，请于收到之日起 7 个工作日内书面提出，逾期视为确认。
三、经双方确认的对账单作为结算依据，并不免除双方原合同项下的权利义务。`,
		},
	}
}

// seedBuiltinTerms inserts missing default clause entries and returns their ids
// keyed by code. Existing user edits are never overwritten.
func seedBuiltinTerms(ctx context.Context, store *Store) (map[string]int64, error) {
	ids := make(map[string]int64, len(builtinTermsList()))
	for _, builtin := range builtinTermsList() {
		existing, err := store.GetTermsByCode(ctx, identity.TenantID, builtin.Code)
		if err == nil {
			ids[builtin.Code] = existing.ID
			continue
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("printing seed: load terms %s: %w", builtin.Code, err)
		}
		entry := &Terms{
			TenantID: identity.TenantID,
			Code:     builtin.Code,
			Name:     builtin.Name,
			Content:  builtin.Content,
			Enabled:  true,
		}
		if err := store.InsertTerms(ctx, audit.Actor{TenantID: identity.TenantID}, entry); err != nil {
			return nil, fmt.Errorf("printing seed: insert terms %s: %w", builtin.Code, err)
		}
		ids[builtin.Code] = entry.ID
	}
	return ids, nil
}

// SetTemplateTerms links a template to a clause entry without creating a new
// template version. It only fills an empty link so user choices are preserved.
func (s *Store) SetTemplateTerms(ctx context.Context, tenantID, templateID, termsID int64) error {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE doc_template SET terms_id = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL AND terms_id IS NULL`,
		termsID, tenantID, templateID); err != nil {
		return fmt.Errorf("link template terms: %w", err)
	}
	return nil
}

// RefreshBuiltinTemplate refreshes an untouched (v1) built-in template model
// and clause link in place. User-saved templates have a version above 1 and
// are never touched.
func (s *Store) RefreshBuiltinTemplate(ctx context.Context, tenantID, templateID int64, model TemplateModel, termsID int64) error {
	modelJSON, err := json.Marshal(model)
	if err != nil {
		return fmt.Errorf("marshal builtin template: %w", err)
	}
	var terms any
	if termsID != 0 {
		terms = termsID
	}
	if _, err := s.db.ExecContext(ctx, `
		UPDATE doc_template
		SET model_json = ?, page_size = ?, orientation = ?, terms_id = ?, updated_at = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL AND current_version = 1`,
		string(modelJSON), model.Page.Size, model.Page.Orientation, terms, time.Now().UTC(),
		tenantID, templateID); err != nil {
		return fmt.Errorf("refresh builtin template: %w", err)
	}
	return nil
}
