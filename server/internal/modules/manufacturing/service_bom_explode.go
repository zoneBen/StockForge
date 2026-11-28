package manufacturing

import (
	"context"
	"fmt"
	"sort"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
)

// ExplodeBOM expands a BOM recursively (depth <= 5), returning the component
// tree and aggregated leaf requirements. Intermediate semi-finished products
// with an ACTIVE BOM are expanded; their own requirements are not counted as
// direct materials. Cost fields are only populated with bom.view_cost.
func (s *Service) ExplodeBOM(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64, quantity int64, maxDepth int) (*BOMExplosionDTO, error) {
	root, err := s.store.GetBOM(ctx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if root == nil {
		return nil, apperr.NotFound("BOM not found")
	}
	if quantity <= 0 {
		quantity = 1
	}
	if maxDepth <= 0 || maxDepth > 5 {
		maxDepth = 5
	}
	qty := decimal.NewFromInt(quantity)

	type aggregate struct {
		productID  int64
		skuID      int64
		unitID     int64
		code       string
		name       string
		spec       string
		unitName   string
		required   decimal.Decimal
		purchase   decimal.Decimal
		firstLevel int
	}
	leaf := make(map[string]*aggregate)
	nodes := make([]BOMNodeDTO, 0)
	warnings := make([]string, 0)

	var walk func(bom BOM, parentCode string, required decimal.Decimal, level int, path map[int64]bool) error
	walk = func(bom BOM, parentCode string, required decimal.Decimal, level int, path map[int64]bool) error {
		if !bom.BaseQty.IsPositive() {
			return apperr.Validation("BOM base_qty must be > 0")
		}
		for _, line := range bom.Lines {
			lineRequired := RequiredQuantity(line.QtyPer, required, bom.BaseQty, line.ScrapRate)
			child, err := s.store.ActiveBOM(ctx, tenantID, line.ProductID)
			if err != nil {
				return err
			}
			expand := child != nil && level < maxDepth && !path[line.ProductID] && child.ID != bom.ID
			node := BOMNodeDTO{
				Level: level, ParentCode: parentCode, ProductID: idString(line.ProductID),
				ProductCode: line.ProductCode, ProductName: line.ProductName,
				Spec: specPtr(line.Spec), SKUID: idString(line.SKUID), UnitName: line.UnitName,
				QtyPer: dec.FormatQty(line.QtyPer), ScrapRate: dec.Format(line.ScrapRate, 4),
				RequiredQty: dec.FormatQty(lineRequired), HasBOM: expand,
			}
			if child != nil {
				node.BOMID = optionalID(child.ID)
				node.BOMVersion = child.Version
			}
			nodes = append(nodes, node)
			if len(nodes) > 5000 {
				return apperr.Validation("BOM explosion exceeds 5000 nodes")
			}
			if expand {
				if path[line.ProductID] {
					warnings = append(warnings, fmt.Sprintf("%s 存在循环 BOM，已停止展开", line.ProductName))
					continue
				}
				next := make(map[int64]bool, len(path)+1)
				for key, value := range path {
					next[key] = value
				}
				next[line.ProductID] = true
				if err := walk(*child, line.ProductCode, lineRequired, level+1, next); err != nil {
					return err
				}
				continue
			}
			key := fmt.Sprintf("%d:%d:%d", line.ProductID, line.SKUID, line.UnitID)
			entry, ok := leaf[key]
			if !ok {
				entry = &aggregate{
					productID: line.ProductID, skuID: line.SKUID, unitID: line.UnitID,
					code: line.ProductCode, name: line.ProductName, spec: line.Spec,
					unitName: line.UnitName, purchase: line.PurchasePrice, firstLevel: level,
				}
				leaf[key] = entry
			}
			entry.required = entry.required.Add(lineRequired)
		}
		return nil
	}
	if err := walk(*root, root.ProductCode, qty, 1, map[int64]bool{root.ProductID: true}); err != nil {
		return nil, mapStoreError(err)
	}

	keys := make([]string, 0, len(leaf))
	for key := range leaf {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if leaf[keys[i]].firstLevel != leaf[keys[j]].firstLevel {
			return leaf[keys[i]].firstLevel < leaf[keys[j]].firstLevel
		}
		return leaf[keys[i]].code < leaf[keys[j]].code
	})

	withCost := caps != nil && caps.Has(PermBOMViewCost)
	productIDs := make([]int64, 0, len(leaf))
	for _, entry := range leaf {
		productIDs = append(productIDs, entry.productID)
	}
	avgCosts, err := s.store.AverageCosts(ctx, tenantID, productIDs)
	if err != nil {
		return nil, internal(err)
	}
	requirements := make([]BOMRequirementDTO, 0, len(keys))
	total := decimal.Zero
	for _, key := range keys {
		entry := leaf[key]
		row := BOMRequirementDTO{
			ProductID: idString(entry.productID), ProductCode: entry.code,
			ProductName: entry.name, Spec: specPtr(entry.spec), SKUID: idString(entry.skuID),
			UnitName: entry.unitName, RequiredQty: dec.FormatQty(entry.required),
		}
		if withCost {
			unitCost := entry.purchase
			if avg := avgCosts[entry.productID]; avg.IsPositive() {
				unitCost = avg
			} else if entry.purchase.IsPositive() {
				warnings = append(warnings, fmt.Sprintf("%s 无库存均价，按采购价估算", entry.name))
			}
			amount := entry.required.Mul(unitCost).Round(dec.ScaleAmount)
			total = total.Add(amount)
			costText := dec.FormatCost(unitCost)
			amountText := dec.FormatAmount(amount)
			row.UnitCost = &costText
			row.Amount = &amountText
		}
		requirements = append(requirements, row)
	}

	out := &BOMExplosionDTO{
		BOMID: idString(root.ID), ProductID: idString(root.ProductID), Version: root.Version,
		Quantity: dec.FormatQty(qty), BaseQty: dec.FormatQty(root.BaseQty), MaxDepth: maxDepth,
		Tree: nodes, Requirements: requirements, Warnings: warnings,
	}
	if withCost {
		text := dec.FormatAmount(total)
		out.TotalMaterialCost = &text
	}
	return out, nil
}
