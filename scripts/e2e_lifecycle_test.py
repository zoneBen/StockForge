#!/usr/bin/env python3
"""End-to-end lifecycle smoke test for StockForge.

Covers:
  master data -> purchase receipt -> purchase return -> sales order ->
  partial/complete sales delivery -> sales return -> inventory/lot trace ->
  AP payment -> AR receipt -> partner statements.

This script is intentionally a *test* artifact: it creates uniquely named demo
rows and leaves approved documents behind so the flow can be inspected in the
UI. Failed branch attempts are voided. Run it against a local/test server:

  STOCKFORGE_URL=http://127.0.0.1:8080 \
  STOCKFORGE_ADMIN_PASSWORD=Admin@12345 \
  python scripts/e2e_lifecycle_test.py
"""

from __future__ import annotations

import datetime as dt
import json
import os
import sys
import urllib.error
import urllib.request

BASE = os.environ.get("STOCKFORGE_URL", "http://127.0.0.1:8080").rstrip("/")
ADMIN_LOGIN = os.environ.get("STOCKFORGE_ADMIN_LOGIN", "admin")
ADMIN_PASSWORD = os.environ.get("STOCKFORGE_ADMIN_PASSWORD", "Admin@12345")

TODAY = dt.date.today()
# Statements are generated through the month before the server's current month.
PERIOD_START = (TODAY.replace(day=1) - dt.timedelta(days=1)).replace(day=1)
PERIOD = PERIOD_START.strftime("%Y-%m")
D1 = (PERIOD_START + dt.timedelta(days=9)).isoformat()
D2 = (PERIOD_START + dt.timedelta(days=10)).isoformat()
D3 = (PERIOD_START + dt.timedelta(days=11)).isoformat()
D4 = (PERIOD_START + dt.timedelta(days=12)).isoformat()
D5 = (PERIOD_START + dt.timedelta(days=13)).isoformat()
D6 = (PERIOD_START + dt.timedelta(days=14)).isoformat()
D7 = (PERIOD_START + dt.timedelta(days=15)).isoformat()

TOKEN: str | None = None
RESULTS: list[tuple[str, bool, str]] = []
SUFFIX = f"{int(dt.datetime.now().timestamp()) % 1_000_000:06d}"


def api(method: str, path: str, body: dict | None = None) -> tuple[int, object]:
    data = json.dumps(body).encode("utf-8") if body is not None else None
    request = urllib.request.Request(BASE + path, data=data, method=method)
    request.add_header("Content-Type", "application/json")
    if TOKEN:
        request.add_header("Authorization", "Bearer " + TOKEN)
    try:
        with urllib.request.urlopen(request, timeout=40) as response:
            return response.status, json.load(response)
    except urllib.error.HTTPError as error:
        raw = error.read().decode("utf-8", "replace")
        try:
            payload = json.loads(raw)
        except json.JSONDecodeError:
            payload = {"raw": raw}
        return error.code, payload


def text(payload: object) -> str:
    return json.dumps(payload, ensure_ascii=False)


def message(payload: object) -> str:
    if isinstance(payload, dict):
        for key in ("message_zh", "message", "code", "raw"):
            value = payload.get(key)
            if value:
                return str(value)
    return text(payload)[:300]


def record(step: str, passed: bool, detail: str = "") -> bool:
    RESULTS.append((step, passed, detail))
    print(("PASS  " if passed else "FAIL  ") + step + ((" | " + detail) if detail else ""))
    return passed


def need(step: str, response: tuple[int, object]) -> object:
    status, payload = response
    if not 200 <= status < 300:
        record(step, False, f"HTTP {status}: {message(payload)}")
        raise SystemExit(1)
    record(step, True)
    return payload.get("data", payload)


def expect_error(step: str, response: tuple[int, object], keywords: tuple[str, ...]) -> None:
    status, payload = response
    body = text(payload).lower()
    passed = status >= 400 and any(keyword.lower() in body for keyword in keywords)
    record(step, passed, f"HTTP {status}: {message(payload)}")


def data(response: tuple[int, object]) -> object:
    return response[1].get("data", response[1])  # type: ignore[union-attr]


def rows_for(path: str) -> list[dict]:
    payload = data(api("GET", path))
    if isinstance(payload, dict):
        return payload.get("rows") or payload.get("items") or []
    return payload or []


def stock_quantity(product_id: str, warehouse_id: str) -> str:
    rows = rows_for(f"/api/v1/inventory/stock?product_id={product_id}&warehouse_id={warehouse_id}&page_size=200")
    total = sum(float(row.get("quantity") or 0) for row in rows)
    return f"{total:.6f}"


def arap(type_: str, partner_id: str) -> dict:
    payload = data(api("GET", f"/api/v1/ar-ap?type={type_}&partner_id={partner_id}&page_size=200"))
    return payload if isinstance(payload, dict) else {"rows": [], "totals": {}}


def bill(payload: dict, doc_no: str) -> dict | None:
    return next((row for row in payload.get("rows", []) if row.get("doc_no") == doc_no), None)


def get_doc(doc_id: str) -> dict:
    return data(api("GET", f"/api/v1/documents/{doc_id}"))


def submit_and_approve(step: str, doc_id: str) -> dict:
    need(step + " · 提交", api("POST", f"/api/v1/documents/{doc_id}/submit"))
    return need(step + " · 审核", api("POST", f"/api/v1/documents/{doc_id}/approve"))


def create_doc(step: str, doc_type: str, doc_date: str, partner_id: str, warehouse_id: str,
               lines: list[dict], source_doc_id: str | None = None, remark: str = "") -> dict:
    body: dict = {
        "doc_type": doc_type,
        "doc_date": doc_date,
        "partner_id": partner_id,
        "warehouse_id": warehouse_id,
        "remark": remark,
        "lines": lines,
    }
    if source_doc_id:
        body["source_doc_id"] = source_doc_id
    created = need(step, api("POST", "/api/v1/documents", body))
    return submit_and_approve(step, created["id"])


def create_draft(step: str, body: dict) -> dict:
    return need(step, api("POST", "/api/v1/documents", body))


def void_or_note(step: str, doc_id: str) -> None:
    status, payload = api("POST", f"/api/v1/documents/{doc_id}/void")
    record(step, 200 <= status < 300, message(payload))


def main() -> int:
    global TOKEN
    login = api("POST", "/api/v1/auth/login", {"login_name": ADMIN_LOGIN, "password": ADMIN_PASSWORD})
    if login[0] != 200:
        print("login failed:", login[0], message(login[1]))
        return 1
    TOKEN = login[1]["data"]["access_token"]  # type: ignore[index]
    record("管理员登录", True)

    # ---------------------------------------------------------------- master data
    unit = need("创建基本单位", api("POST", "/api/v1/units", {"name": f"E2E件{SUFFIX}", "decimals": 0}))
    box = need("创建副单位", api("POST", "/api/v1/units", {"name": f"E2E箱{SUFFIX}", "decimals": 0}))
    category = need("创建分类", api("POST", "/api/v1/categories", {"name": f"E2E分类{SUFFIX}"}))
    warehouse = need("创建仓库", api("POST", "/api/v1/warehouses", {"code": f"E2EWH{SUFFIX}", "name": f"E2E仓{SUFFIX}"}))
    supplier = need("创建供应商", api("POST", "/api/v1/partners", {
        "code": f"E2ESUP{SUFFIX}", "name": f"E2E供应商{SUFFIX}", "partner_type": "SUPPLIER",
        "contact": "测试采购", "payment_days": 30,
    }))
    customer = need("创建客户", api("POST", "/api/v1/partners", {
        "code": f"E2ECUS{SUFFIX}", "name": f"E2E客户{SUFFIX}", "partner_type": "CUSTOMER",
        "contact": "测试销售", "credit_limit": "100000", "payment_days": 30,
    }))
    account = need("创建资金账户", api("POST", "/api/v1/accounts", {
        "name": f"E2E现金{SUFFIX}", "account_type": "CASH", "initial_amount": "100000",
    }))
    product = need("创建商品", api("POST", "/api/v1/products", {
        "code": f"E2EP{SUFFIX}",
        "name": f"E2E成品{SUFFIX}",
        "category_id": category["id"],
        "product_type": "FINISHED",
        "base_unit_id": unit["id"],
        "spec": "E2E 规格",
        "barcode_default": f"E2EBC{SUFFIX}",
        "purchase_price": "10",
        "retail_price": "30",
        "wholesale_price": "25",
        "min_price": "20",
        "low_safe_stock": "5",
        "track_batch": True,
        "unit_conversions": [{"unit_id": box["id"], "ratio_to_base": "12"}],
    }))
    product_id = product["id"]
    sku_id = product["default_sku_id"]
    base_unit = product["base_unit_id"]
    if not record("商品默认 SKU / 单位换算", bool(sku_id) and len(product.get("unit_conversions") or []) == 1):
        return 1

    # ---------------------------------------------------------------- purchase in
    receipt = create_doc("采购入库", "PURCHASE_RECEIPT", D1, supplier["id"], warehouse["id"], [{
        "product_id": product_id, "sku_id": sku_id, "unit_id": base_unit,
        "quantity": "10", "unit_price": "10", "batch_no": f"LOT-{SUFFIX}-A",
    }], remark="E2E 采购入库")
    record("采购入库金额", abs(float(receipt["total_amount"]) - 100) < 0.0001, receipt["total_amount"])
    record("采购入库后库存 = 10", stock_quantity(product_id, warehouse["id"]) == "10.000000", stock_quantity(product_id, warehouse["id"]))
    ap = arap("AP", supplier["id"])
    receipt_bill = bill(ap, receipt["doc_no"])
    record("采购入库形成应付 100", bool(receipt_bill) and abs(float(receipt_bill["open_debt"]) - 100) < 0.0001,
           receipt_bill["open_debt"] if receipt_bill else "missing")
    receipt_detail = get_doc(receipt["id"])
    receipt_line = receipt_detail["lines"][0]

    # over-return branch
    expect_error("超额采购退货在创建时被拒绝", api("POST", "/api/v1/documents", {
        "doc_type": "PURCHASE_RETURN", "doc_date": D2, "partner_id": supplier["id"],
        "warehouse_id": warehouse["id"], "source_doc_id": receipt["id"],
        "remark": "E2E 超额采购退货",
        "lines": [{"product_id": product_id, "sku_id": sku_id, "unit_id": base_unit,
                   "quantity": "20", "unit_price": "10", "source_line_id": receipt_line["id"]}],
    }), ("remaining", "超出", "超过"))

    purchase_return = create_doc("采购退货", "PURCHASE_RETURN", D2, supplier["id"], warehouse["id"], [{
        "product_id": product_id, "sku_id": sku_id, "unit_id": base_unit,
        "quantity": "2", "unit_price": "10", "source_line_id": receipt_line["id"],
    }], source_doc_id=receipt["id"], remark="E2E 采购退货")
    record("采购退货后库存 = 8", stock_quantity(product_id, warehouse["id"]) == "8.000000", stock_quantity(product_id, warehouse["id"]))
    ap = arap("AP", supplier["id"])
    return_bill = bill(ap, purchase_return["doc_no"])
    record("采购退货形成负应付 -20", bool(return_bill) and abs(float(return_bill["open_debt"]) + 20) < 0.0001,
           return_bill["open_debt"] if return_bill else "missing")
    record("采购退货后应付净额 = 80", abs(float(ap["totals"]["open_debt"]) - 80) < 0.0001,
           ap["totals"].get("open_debt"))

    # ---------------------------------------------------------------- sales order
    order = create_doc("销售订单", "SALES_ORDER", D3, customer["id"], warehouse["id"], [{
        "product_id": product_id, "sku_id": sku_id, "unit_id": base_unit,
        "quantity": "5", "unit_price": "30",
    }], remark="E2E 销售订单")
    order_detail = get_doc(order["id"])
    order_line = order_detail["lines"][0]
    record("销售订单审核不扣库存", stock_quantity(product_id, warehouse["id"]) == "8.000000", stock_quantity(product_id, warehouse["id"]))
    record("销售订单初始履约 = NONE", order_detail["fulfillment_status"] == "NONE", order_detail["fulfillment_status"])
    record("销售订单不形成应收", bill(arap("AR", customer["id"]), order["doc_no"]) is None)

    # over-delivery branch
    expect_error("超额出库在创建时被拒绝", api("POST", "/api/v1/documents", {
        "doc_type": "SALES_DELIVERY", "doc_date": D4, "partner_id": customer["id"],
        "warehouse_id": warehouse["id"], "source_doc_id": order["id"],
        "remark": "E2E 超额出库",
        "lines": [{"product_id": product_id, "sku_id": sku_id, "unit_id": base_unit,
                   "quantity": "6", "unit_price": "30", "source_line_id": order_line["id"]}],
    }), ("remaining", "超出", "超过"))

    # partial delivery
    delivery1 = create_doc("销售出库（部分）", "SALES_DELIVERY", D4, customer["id"], warehouse["id"], [{
        "product_id": product_id, "sku_id": sku_id, "unit_id": base_unit,
        "quantity": "2", "unit_price": "30", "source_line_id": order_line["id"],
    }], source_doc_id=order["id"], remark="E2E 部分出库")
    order_detail = get_doc(order["id"])
    record("部分出库后履约 = PARTIAL", order_detail["fulfillment_status"] == "PARTIAL", order_detail["fulfillment_status"])
    record("部分出库后已履约 2/5", order_detail["lines"][0]["fulfilled_quantity"] == "2", order_detail["lines"][0]["fulfilled_quantity"])
    record("部分出库后库存 = 6", stock_quantity(product_id, warehouse["id"]) == "6.000000", stock_quantity(product_id, warehouse["id"]))
    ar = arap("AR", customer["id"])
    delivery1_bill = bill(ar, delivery1["doc_no"])
    record("部分出库形成应收 60", bool(delivery1_bill) and abs(float(delivery1_bill["open_debt"]) - 60) < 0.0001,
           delivery1_bill["open_debt"] if delivery1_bill else "missing")
    delivery1_detail = get_doc(delivery1["id"])
    delivery1_line = delivery1_detail["lines"][0]

    # remaining delivery
    delivery2 = create_doc("销售出库（剩余）", "SALES_DELIVERY", D5, customer["id"], warehouse["id"], [{
        "product_id": product_id, "sku_id": sku_id, "unit_id": base_unit,
        "quantity": "3", "unit_price": "30", "source_line_id": order_line["id"],
    }], source_doc_id=order["id"], remark="E2E 剩余出库")
    order_detail = get_doc(order["id"])
    record("全部出库后履约 = COMPLETE", order_detail["fulfillment_status"] == "COMPLETE", order_detail["fulfillment_status"])
    record("全部出库后已履约 5/5", order_detail["lines"][0]["fulfilled_quantity"] == "5", order_detail["lines"][0]["fulfilled_quantity"])
    record("全部出库后库存 = 3", stock_quantity(product_id, warehouse["id"]) == "3.000000", stock_quantity(product_id, warehouse["id"]))
    ar = arap("AR", customer["id"])
    delivery2_bill = bill(ar, delivery2["doc_no"])
    record("剩余出库形成应收 90", bool(delivery2_bill) and abs(float(delivery2_bill["open_debt"]) - 90) < 0.0001,
           delivery2_bill["open_debt"] if delivery2_bill else "missing")
    delivery2_detail = get_doc(delivery2["id"])
    delivery2_line = delivery2_detail["lines"][0]

    # ---------------------------------------------------------------- sales return
    sales_return = create_doc("销售退货", "SALES_RETURN", D6, customer["id"], warehouse["id"], [{
        "product_id": product_id, "sku_id": sku_id, "unit_id": base_unit,
        "quantity": "1", "unit_price": "30", "source_line_id": delivery2_line["id"],
    }], source_doc_id=delivery2["id"], remark="E2E 销售退货")
    record("销售退货后库存 = 4", stock_quantity(product_id, warehouse["id"]) == "4.000000", stock_quantity(product_id, warehouse["id"]))
    ar = arap("AR", customer["id"])
    return_bill = bill(ar, sales_return["doc_no"])
    record("销售退货形成负应收 -30", bool(return_bill) and abs(float(return_bill["open_debt"]) + 30) < 0.0001,
           return_bill["open_debt"] if return_bill else "missing")
    record("销售退货后 AR 合计 = 120", abs(float(ar["totals"]["open_debt"]) - 120) < 0.0001, ar["totals"].get("open_debt"))
    record("销售退货不改变订单履约", get_doc(order["id"])["fulfillment_status"] == "COMPLETE")

    # over-return branch (delivery2 delivered 3, returned 1 => remaining 2)
    expect_error("超额销售退货在创建时被拒绝", api("POST", "/api/v1/documents", {
        "doc_type": "SALES_RETURN", "doc_date": D6, "partner_id": customer["id"],
        "warehouse_id": warehouse["id"], "source_doc_id": delivery2["id"],
        "remark": "E2E 超额销售退货",
        "lines": [{"product_id": product_id, "sku_id": sku_id, "unit_id": base_unit,
                   "quantity": "5", "unit_price": "30", "source_line_id": delivery2_line["id"]}],
    }), ("remaining", "超出", "超过"))

    # insufficient stock branch
    low_stock = create_draft("库存不足出库创建", {
        "doc_type": "SALES_DELIVERY", "doc_date": D7, "partner_id": customer["id"],
        "warehouse_id": warehouse["id"], "remark": "E2E 库存不足",
        "lines": [{"product_id": product_id, "sku_id": sku_id, "unit_id": base_unit,
                   "quantity": "100", "unit_price": "30"}],
    })
    need("库存不足出库提交", api("POST", f"/api/v1/documents/{low_stock['id']}/submit"))
    expect_error("库存不足出库被拒绝", api("POST", f"/api/v1/documents/{low_stock['id']}/approve"),
                 ("stock", "库存"))
    void_or_note("作废库存不足出库", low_stock["id"])
    record("库存不足后库存仍为 4", stock_quantity(product_id, warehouse["id"]) == "4.000000", stock_quantity(product_id, warehouse["id"]))

    # ---------------------------------------------------------------- AP payment
    ap = arap("AP", supplier["id"])
    receipt_bill = bill(ap, receipt["doc_no"])
    payment = need("创建采购付款", api("POST", "/api/v1/payments", {
        "payment_type": "PAYMENT", "partner_id": supplier["id"], "account_id": account["id"],
        "amount": "50", "doc_date": D7, "remark": "E2E 采购付款",
        "allocations": [{"bill_id": receipt_bill["id"], "amount": "50"}],
    }))
    need("采购付款提交", api("POST", f"/api/v1/payments/{payment['id']}/submit"))
    need("采购付款审核", api("POST", f"/api/v1/payments/{payment['id']}/approve"))
    ap = arap("AP", supplier["id"])
    record("付款后应付净额 = 30", abs(float(ap["totals"]["open_debt"]) - 30) < 0.0001,
           ap["totals"].get("open_debt"))
    account_detail = need("读取资金账户", api("GET", f"/api/v1/accounts/{account['id']}"))
    record("付款后账户余额 = 99950", abs(float(account_detail["balance"]) - 99950) < 0.0001, account_detail["balance"])
    expect_error("付款超额核销被拒绝", api("POST", "/api/v1/payments", {
        "payment_type": "PAYMENT", "partner_id": supplier["id"], "account_id": account["id"],
        "amount": "100", "doc_date": D7,
        "allocations": [{"bill_id": receipt_bill["id"], "amount": "100"}],
    }), ("open", "超过", "exceed", "分配", "核销"))
    expect_error("付款重复核销同一账单被拒绝", api("POST", "/api/v1/payments", {
        "payment_type": "PAYMENT", "partner_id": supplier["id"], "account_id": account["id"],
        "amount": "60", "doc_date": D7,
        "allocations": [
            {"bill_id": receipt_bill["id"], "amount": "30"},
            {"bill_id": receipt_bill["id"], "amount": "30"},
        ],
    }), ("duplicate", "重复"))

    # ---------------------------------------------------------------- AR receipt
    ar = arap("AR", customer["id"])
    delivery1_bill = bill(ar, delivery1["doc_no"])
    delivery2_bill = bill(ar, delivery2["doc_no"])
    customer_receipt = need("创建销售收款", api("POST", "/api/v1/payments", {
        "payment_type": "RECEIPT", "partner_id": customer["id"], "account_id": account["id"],
        "amount": "100", "doc_date": D7, "remark": "E2E 销售收款",
        "allocations": [
            {"bill_id": delivery1_bill["id"], "amount": "60"},
            {"bill_id": delivery2_bill["id"], "amount": "40"},
        ],
    }))
    need("销售收款提交", api("POST", f"/api/v1/payments/{customer_receipt['id']}/submit"))
    need("销售收款审核", api("POST", f"/api/v1/payments/{customer_receipt['id']}/approve"))
    ar = arap("AR", customer["id"])
    delivery1_bill = bill(ar, delivery1["doc_no"])
    delivery2_bill = bill(ar, delivery2["doc_no"])
    record("首张出库已收清", bool(delivery1_bill) and abs(float(delivery1_bill["open_debt"])) < 0.0001,
           delivery1_bill["open_debt"] if delivery1_bill else "missing")
    record("第二张出库未结 50", bool(delivery2_bill) and abs(float(delivery2_bill["open_debt"]) - 50) < 0.0001,
           delivery2_bill["open_debt"] if delivery2_bill else "missing")
    record("收款后 AR 合计 = 20", abs(float(ar["totals"]["open_debt"]) - 20) < 0.0001, ar["totals"].get("open_debt"))
    account_detail = need("再次读取资金账户", api("GET", f"/api/v1/accounts/{account['id']}"))
    record("收款后账户余额 = 100050", abs(float(account_detail["balance"]) - 100050) < 0.0001, account_detail["balance"])

    # cross-partner allocation branch
    expect_error("跨往来单位核销被拒绝", api("POST", "/api/v1/payments", {
        "payment_type": "RECEIPT", "partner_id": customer["id"], "account_id": account["id"],
        "amount": "10", "doc_date": D7,
        "allocations": [{"bill_id": receipt_bill["id"] if receipt_bill else "0", "amount": "10"}],
    }), ("partner", "往来", "不同", "not a"))

    # ---------------------------------------------------------------- blockers
    expect_error("已核销出库不能反审核", api("POST", f"/api/v1/documents/{delivery1['id']}/unapprove"),
                 ("finance", "资金", "占用", "核销", "allocation"))
    expect_error("有下游出库的销售订单不能反审核", api("POST", f"/api/v1/documents/{order['id']}/unapprove"),
                 ("downstream", "下游", "已出库", "关联"))
    expect_error("有下游退货的采购入库不能反审核", api("POST", f"/api/v1/documents/{receipt['id']}/unapprove"),
                 ("downstream", "下游", "已退货", "关联"))

    # ---------------------------------------------------------------- trace
    trace = data(api("GET", f"/api/v1/inventory/documents/{delivery2['id']}/trace?depth=3&max_nodes=200"))
    sources = (trace.get("lines") or [{}])[0].get("sources") or []
    record("销售出库可追溯到采购批次", bool(sources),
           f"{len(sources)} sources" if sources else "no sources")
    record("追溯来源包含采购入库或批次",
           any(str(receipt["doc_no"]) in text(source) or f"LOT-{SUFFIX}-A" in text(source) for source in sources),
           text(sources[:1])[:300])

    # ---------------------------------------------------------------- statements
    ensured = need("补齐月度对账单", api("POST", "/api/v1/finance/partner-statements/ensure"))
    record("对账期间为测试月份", ensured.get("through_period") == PERIOD, str(ensured))
    for partner, expected_closing, label in [(customer, 20.0, "客户"), (supplier, 30.0, "供应商")]:
        statements = rows_for(f"/api/v1/finance/partner-statements?partner_id={partner['id']}&period={PERIOD}&page_size=200")
        statement = statements[0] if statements else None
        record(f"{label} {PERIOD} 对账单已生成", bool(statement), text(statements)[:200])
        if not statement:
            continue
        record(f"{label}对账单期末余额 = {expected_closing:g}",
               abs(float(statement["closing_balance"]) - expected_closing) < 0.0001,
               statement["closing_balance"])
        statement_detail = need(f"读取{label}对账单", api("GET", f"/api/v1/finance/partner-statements/{statement['id']}"))
        record(f"{label}对账单有明细", len(statement_detail.get("lines") or []) > 0,
               str(len(statement_detail.get("lines") or [])))
        approved = need(f"审核{label}对账单", api("POST", f"/api/v1/finance/partner-statements/{statement['id']}/approve"))
        record(f"{label}对账单状态 = APPROVED", approved.get("status") == "APPROVED", str(approved.get("status")))
        expect_error(f"{label}对账单重复审核被拒绝", api("POST", f"/api/v1/finance/partner-statements/{statement['id']}/approve"),
                     ("approved", "已审核", "状态"))

    # ---------------------------------------------------------------- report
    print("\n================ E2E SUMMARY ================")
    failed = [row for row in RESULTS if not row[1]]
    for step, passed, detail in RESULTS:
        print(("PASS  " if passed else "FAIL  ") + step + ((" | " + detail) if detail and not passed else ""))
    print(f"\n{len(RESULTS) - len(failed)} passed, {len(failed)} failed")
    if failed:
        print("\nFAILED:")
        for step, _, detail in failed:
            print(" -", step, "|", detail)
    print("test product:", product.get("code"), product_id)
    return 1 if failed else 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except KeyboardInterrupt:
        raise SystemExit(130)
