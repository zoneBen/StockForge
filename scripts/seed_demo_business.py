#!/usr/bin/env python3
"""Seed a realistic electronic-components manufacturer into StockForge.

The script talks to the running HTTP API (not MySQL directly), so every stock
posting, AR/AP balance, approval and audit row is produced by the real business
logic. Master data is idempotent by code/name; documents are appended on each
run.

Usage:
  python scripts/seed_demo_business.py
  STOCKFORGE_URL=http://127.0.0.1:8080 STOCKFORGE_ADMIN_PASSWORD=Admin@12345 \
    python scripts/seed_demo_business.py

Requires Python 3.9+ and a running server with the seeded admin account.
"""

from __future__ import annotations

import json
import os
import sys
import urllib.error
import urllib.parse
import urllib.request
from datetime import date, datetime, timedelta

BASE = os.environ.get("STOCKFORGE_URL", "http://127.0.0.1:8080").rstrip("/")
ADMIN_LOGIN = os.environ.get("STOCKFORGE_ADMIN_LOGIN", "admin")
ADMIN_PASSWORD = os.environ.get("STOCKFORGE_ADMIN_PASSWORD", "Admin@12345")
TODAY = date(2026, 11, 28)


def days_ago(n: int) -> str:
    return (TODAY - timedelta(days=n)).isoformat()


class Api:
    def __init__(self) -> None:
        self.token = ""

    def call(self, method: str, path: str, body: object | None = None) -> dict:
        data = None if body is None else json.dumps(body).encode("utf-8")
        req = urllib.request.Request(
            BASE + path,
            data=data,
            method=method,
            headers={
                "Content-Type": "application/json",
                "Accept": "application/json",
                **({"Authorization": "Bearer " + self.token} if self.token else {}),
            },
        )
        try:
            with urllib.request.urlopen(req, timeout=30) as resp:
                return json.load(resp)
        except urllib.error.HTTPError as exc:
            detail = exc.read().decode("utf-8", "replace")
            raise RuntimeError(f"{method} {path} -> {exc.code}: {detail}") from exc

    def data(self, method: str, path: str, body: object | None = None):
        return self.call(method, path, body).get("data")

    def login(self) -> None:
        payload = self.data(
            "POST",
            "/api/v1/auth/login",
            {"login_name": ADMIN_LOGIN, "password": ADMIN_PASSWORD},
        )
        self.token = payload["access_token"]


api = Api()


def get_all(path: str, query: str = "", page_size: int = 200) -> list[dict]:
    sep = "&" if "?" in path else "?"
    url = f"{path}{sep}page=1&page_size={page_size}"
    if query:
        url += f"&q={urllib.parse.quote(query)}"
    data = api.data("GET", url)
    return data if isinstance(data, list) else []


def find_by(path: str, key: str, value: str, query: str = "") -> dict | None:
    for row in get_all(path, query or value):
        if str(row.get(key, "")).lower() == value.lower():
            return row
    return None


def ensure_unit(name: str) -> dict:
    for unit in get_all("/api/v1/units"):
        if unit["name"] == name:
            return unit
    return api.data("POST", "/api/v1/units", {"name": name, "decimals": 3 if name in ("千克", "克", "米") else 0})


def ensure_category(name: str) -> dict:
    for category in get_all("/api/v1/categories"):
        if category["name"] == name:
            return category
    return api.data("POST", "/api/v1/categories", {"name": name, "sort_no": 10})


def ensure_warehouse(code: str, name: str, is_default: bool = False) -> dict:
    existing = find_by("/api/v1/warehouses", "code", code)
    if existing:
        return existing
    return api.data(
        "POST",
        "/api/v1/warehouses",
        {"code": code, "name": name, "is_default": is_default, "enabled": True},
    )


def ensure_partner(code: str, name: str, partner_type: str, **extra) -> dict:
    existing = find_by("/api/v1/partners", "code", code)
    if existing:
        return existing
    body = {"code": code, "name": name, "partner_type": partner_type, "enabled": True, **extra}
    return api.data("POST", "/api/v1/partners", body)


def ensure_product(code: str, name: str, product_type: str, unit_id: str, category_id: str, **extra) -> dict:
    existing = find_by("/api/v1/products", "code", code)
    if existing:
        return existing
    body = {
        "code": code,
        "name": name,
        "product_type": product_type,
        "base_unit_id": unit_id,
        "category_id": category_id,
        "enabled": True,
        **extra,
    }
    return api.data("POST", "/api/v1/products", body)


def ensure_account(name: str, account_type: str, initial_amount: str) -> dict:
    for account in get_all("/api/v1/accounts"):
        if account["name"] == name:
            return account
    return api.data(
        "POST",
        "/api/v1/accounts",
        {"name": name, "account_type": account_type, "initial_amount": initial_amount},
    )


def doc_line(product: dict, quantity: str, unit_price: str, **extra) -> dict:
    return {
        "product_id": product["id"],
        "sku_id": product["default_sku_id"],
        "unit_id": product["base_unit_id"],
        "quantity": quantity,
        "unit_price": unit_price,
        **extra,
    }


def find_document(doc_type: str, remark: str) -> dict | None:
    rows = api.data("GET", f"/api/v1/documents?doc_type={doc_type}&page_size=200") or []
    for row in rows:
        if row.get("remark") == remark:
            return api.data("GET", f"/api/v1/documents/{row['id']}")
    return None


def create_document(
    doc_type: str,
    doc_date: str,
    warehouse_id: str,
    lines: list[dict],
    partner_id: str | None = None,
    source_doc_id: str | None = None,
    payment_method: str | None = None,
    remark: str = "",
    submit: bool = True,
    approve: bool = True,
) -> dict:
    body: dict = {
        "doc_type": doc_type,
        "doc_date": doc_date,
        "warehouse_id": warehouse_id,
        "lines": lines,
        "remark": remark,
    }
    if partner_id:
        body["partner_id"] = partner_id
    if source_doc_id:
        body["source_doc_id"] = source_doc_id
    if payment_method:
        body["payment_method"] = payment_method
    if remark:
        existing = find_document(doc_type, remark)
        if existing is not None:
            if submit and existing["status"] == "DRAFT":
                api.data("POST", f"/api/v1/documents/{existing['id']}/submit")
                existing = api.data("GET", f"/api/v1/documents/{existing['id']}")
            if approve and existing["status"] == "SUBMITTED":
                existing = api.data("POST", f"/api/v1/documents/{existing['id']}/approve")
            return existing
    document = api.data("POST", "/api/v1/documents", body)
    if submit:
        api.data("POST", f"/api/v1/documents/{document['id']}/submit")
    if approve:
        document = api.data("POST", f"/api/v1/documents/{document['id']}/approve")
    return document


def create_bom(product: dict, name: str, lines: list[dict], operations: list[dict]) -> dict:
    existing = api.data("GET", f"/api/v1/bom?product_id={product['id']}&page_size=50") or []
    for bom in existing:
        if bom.get("status") == "ACTIVE":
            return api.data("GET", f"/api/v1/bom/{bom['id']}")
    body = {
        "product_id": product["id"],
        "name": name,
        "base_qty": "1",
        "lines": lines,
        "operations": operations,
    }
    bom = api.data("POST", "/api/v1/bom", body)
    api.data("POST", f"/api/v1/bom/{bom['id']}/activate", {"version_no": bom["version_no"]})
    return api.data("GET", f"/api/v1/bom/{bom['id']}")


def bom_line(product: dict, qty: str, scrap: str = "0.02") -> dict:
    return {
        "product_id": product["id"],
        "sku_id": product["default_sku_id"],
        "unit_id": product["base_unit_id"],
        "qty_per": qty,
        "scrap_rate": scrap,
    }


def produce(product: dict, bom: dict, qty: str, material_warehouse: str, target_warehouse: str, plan_date: str, issue: bool = True, complete: bool = True) -> dict:
    orders = api.data("GET", f"/api/v1/work-orders?product_id={product['id']}&page_size=100") or []
    matched = next(
        (
            order for order in orders
            if order.get("status") != "CLOSED"
            and abs(float(order.get("planned_qty") or 0) - float(qty)) < 0.000001
            and (order.get("planned_start") or "")[:10] == plan_date
        ),
        None,
    )
    if matched:
        order = api.data("GET", f"/api/v1/work-orders/{matched['id']}")
    else:
        created = api.data(
            "POST",
            "/api/v1/work-orders",
            {
                "product_id": product["id"],
                "bom_id": bom["id"],
                "planned_qty": qty,
                "warehouse_id": material_warehouse,
                "planned_start": plan_date,
                "planned_end": plan_date,
                "remark": "演示生产",
            },
        )
        order = api.data("GET", f"/api/v1/work-orders/{created['id']}")

    if order["status"] == "COMPLETED":
        return order
    if order["status"] == "DRAFT":
        api.data("POST", f"/api/v1/work-orders/{order['id']}/release")
        order = api.data("GET", f"/api/v1/work-orders/{order['id']}")
    if not issue:
        return order

    remaining_materials = []
    for material in order["materials"]:
        remaining = float(material["required_qty"]) - float(material["issued_qty"])
        if remaining > 0.000001:
            remaining_materials.append({"material_id": material["id"], "quantity": f"{remaining:.6f}"})
    if remaining_materials:
        api.data(
            "POST",
            f"/api/v1/work-orders/{order['id']}/issue",
            {"warehouse_id": material_warehouse, "lines": remaining_materials, "remark": "演示领料"},
        )
        order = api.data("GET", f"/api/v1/work-orders/{order['id']}")

    operations = sorted(order["operations"], key=lambda item: item["seq_no"])
    for index, operation in enumerate(operations):
        if not complete and index > 0:
            break
        if operation["status"] == "DONE":
            continue
        remaining = float(qty) - float(operation.get("good_qty") or 0)
        if remaining <= 0.000001:
            continue
        api.data(
            "POST",
            f"/api/v1/work-orders/{order['id']}/report",
            {
                "operation_id": operation["id"],
                "good_qty": f"{remaining:.6f}",
                "scrap_qty": "0",
                "started_at": plan_date + "T08:00:00Z",
                "finished_at": plan_date + "T10:00:00Z",
            },
        )
    if complete:
        order = api.data("GET", f"/api/v1/work-orders/{order['id']}")
        remaining = float(qty) - float(order.get("completed_qty") or 0)
        if remaining > 0.000001:
            api.data(
                "POST",
                f"/api/v1/work-orders/{order['id']}/complete",
                {"quantity": f"{remaining:.6f}", "warehouse_id": target_warehouse, "occurred_at": plan_date},
            )
    return api.data("GET", f"/api/v1/work-orders/{order['id']}")


def create_payment(
    payment_type: str,
    account_id: str,
    amount: str,
    doc_date: str,
    partner_id: str | None = None,
    allocations: list[dict] | None = None,
    target_account_id: str | None = None,
    approve: bool = True,
    remark: str = "",
) -> dict:
    body: dict = {
        "payment_type": payment_type,
        "account_id": account_id,
        "amount": amount,
        "doc_date": doc_date,
        "remark": remark,
    }
    if partner_id:
        body["partner_id"] = partner_id
    if allocations:
        body["allocations"] = allocations
    if target_account_id:
        body["target_account_id"] = target_account_id
    existing = None
    if remark:
        for row in get_all("/api/v1/payments"):
            if row.get("remark") == remark and row.get("status") != "VOID":
                existing = api.data("GET", f"/api/v1/payments/{row['id']}")
                break
    payment = existing or api.data("POST", "/api/v1/payments", body)
    if payment["status"] == "DRAFT":
        api.data("POST", f"/api/v1/payments/{payment['id']}/submit")
        payment = api.data("GET", f"/api/v1/payments/{payment['id']}")
    if approve and payment["status"] == "SUBMITTED":
        payment = api.data("POST", f"/api/v1/payments/{payment['id']}/approve")
    return payment


def main() -> int:
    api.login()
    print("logged in as", ADMIN_LOGIN)

    units = {name: ensure_unit(name) for name in ["个", "片", "台", "套", "千克", "米", "升"]}
    cat_electronics = ensure_category("电子元件")
    cat_structure = ensure_category("结构件")
    cat_packaging = ensure_category("包装材料")
    cat_semi = ensure_category("半成品")
    cat_finished = ensure_category("成品")

    wh_raw = ensure_warehouse("WH-RAW", "原料仓", True)
    wh_semi = ensure_warehouse("WH-SEMI", "半成品仓")
    wh_fg = ensure_warehouse("WH-FG", "成品仓")
    wh_store = ensure_warehouse("WH-STORE", "门店仓")

    customers = {
        "east": ensure_partner("CUS-EAST", "华东智控有限公司", "CUSTOMER", credit_limit="50000", payment_days=30, contact="王工", phone="13800001001"),
        "sz": ensure_partner("CUS-SZ", "深圳绿联科技", "CUSTOMER", credit_limit="30000", payment_days=15, contact="李工", phone="13800001002"),
        "cd": ensure_partner("CUS-CD", "成都天工电子", "CUSTOMER", credit_limit="20000", payment_days=30, contact="赵工", phone="13800001003"),
        "hk": ensure_partner("CUS-HK", "香港环宇贸易", "CUSTOMER", credit_limit="80000", payment_days=45, contact="陈先生", phone="852-90001004"),
    }
    suppliers = {
        "hqb": ensure_partner("SUP-HQB", "华强北电子元件商行", "SUPPLIER", payment_days=15, contact="刘经理", phone="13900002001"),
        "pcb": ensure_partner("SUP-PCB", "深圳精工 PCB 制造", "SUPPLIER", payment_days=30, contact="周经理", phone="13900002002"),
        "case": ensure_partner("SUP-CASE", "东莞精密结构件厂", "SUPPLIER", payment_days=30, contact="何经理", phone="13900002003"),
        "pack": ensure_partner("SUP-PACK", "东莞包装材料", "SUPPLIER", payment_days=15, contact="吴经理", phone="13900002004"),
    }

    products = {
        "res": ensure_product("EC-R0603-10K", "贴片电阻 0603 10KΩ", "RAW", units["片"]["id"], cat_electronics["id"], purchase_price="0.006", retail_price="0.02", min_price="0.005", low_safe_stock="5000", high_safe_stock="50000", spec="0603 10KΩ ±1%"),
        "cap": ensure_product("EC-C0805-10U", "贴片电容 0805 10μF", "RAW", units["片"]["id"], cat_electronics["id"], purchase_price="0.025", retail_price="0.05", low_safe_stock="3000", high_safe_stock="30000", spec="0805 10μF 25V"),
        "pcb": ensure_product("EC-PCB-2L-5050", "双层 PCB 50×50mm", "RAW", units["片"]["id"], cat_electronics["id"], purchase_price="7.50", retail_price="12.00", low_safe_stock="200", high_safe_stock="2000", spec="FR-4 1.6mm 沉金"),
        "esp": ensure_product("EC-ESP32S3", "ESP32-S3-WROOM 模组", "RAW", units["个"]["id"], cat_electronics["id"], purchase_price="17.00", retail_price="25.00", low_safe_stock="100", high_safe_stock="1000", spec="8MB Flash 2MB PSRAM"),
        "usbc": ensure_product("EC-USBC-16P", "USB-C 母座 16P", "RAW", units["个"]["id"], cat_electronics["id"], purchase_price="1.10", retail_price="2.00", low_safe_stock="300", high_safe_stock="3000"),
        "ldo": ensure_product("EC-AMS1117-33", "稳压芯片 AMS1117-3.3", "RAW", units["个"]["id"], cat_electronics["id"], purchase_price="0.32", retail_price="0.60", low_safe_stock="300", high_safe_stock="3000"),
        "xtal": ensure_product("EC-XTAL-40M", "晶振 40MHz", "RAW", units["个"]["id"], cat_electronics["id"], purchase_price="0.75", retail_price="1.20", low_safe_stock="200", high_safe_stock="2000"),
        "led": ensure_product("EC-LED-0805-B", "LED 0805 蓝色", "RAW", units["片"]["id"], cat_electronics["id"], purchase_price="0.015", retail_price="0.03", low_safe_stock="2000", high_safe_stock="20000"),
        "hdr": ensure_product("EC-HDR-254-8P", "排针 2.54mm 8P", "RAW", units["个"]["id"], cat_electronics["id"], purchase_price="0.12", retail_price="0.25", low_safe_stock="1000", high_safe_stock="10000"),
        "case": ensure_product("EC-CASE-HUB", "ABS 外壳 黑色", "RAW", units["套"]["id"], cat_structure["id"], purchase_price="3.20", retail_price="5.00", low_safe_stock="100", high_safe_stock="1000"),
        "screw": ensure_product("EC-SCREW-M2X6", "螺丝 M2×6", "RAW", units["个"]["id"], cat_structure["id"], purchase_price="0.04", retail_price="0.10", low_safe_stock="1000", high_safe_stock="10000"),
        "box": ensure_product("EC-BOX-HUB", "彩盒包装", "RAW", units["个"]["id"], cat_packaging["id"], purchase_price="1.20", retail_price="2.00", low_safe_stock="200", high_safe_stock="2000"),
        "tim": ensure_product("EC-TIM-01", "导热硅胶 1g", "RAW", units["个"]["id"], cat_packaging["id"], purchase_price="1.80", retail_price="3.00", low_safe_stock="100", high_safe_stock="1000"),
        "pcba": ensure_product("SEMI-PCBA-S3", "主控板 PCBA-S3", "SEMI", units["片"]["id"], cat_semi["id"], purchase_price="0", retail_price="95.00", low_safe_stock="30", high_safe_stock="500", spec="ESP32-S3 主控板"),
        "hub": ensure_product("FG-SMART-HUB", "智能控制器 SmartHub-S3", "FINISHED", units["台"]["id"], cat_finished["id"], purchase_price="0", retail_price="499.00", wholesale_price="420.00", min_price="380.00", low_safe_stock="20", high_safe_stock="300", spec="Wi-Fi/BLE 智能控制"),
        "env": ensure_product("FG-ENV-NODE", "环境监测节点 EnvNode-S3", "FINISHED", units["台"]["id"], cat_finished["id"], purchase_price="0", retail_price="329.00", wholesale_price="260.00", min_price="240.00", low_safe_stock="10", high_safe_stock="200", spec="温湿度/CO₂"),
    }

    # Purchases (approved receipts) establish raw stock and AP.
    receipts = []
    receipts.append(
        create_document(
            "PURCHASE_RECEIPT", days_ago(85), wh_raw["id"],
            [
                doc_line(products["res"], "5000", "0.006"),
                doc_line(products["cap"], "3000", "0.025"),
                doc_line(products["esp"], "200", "17.00"),
                doc_line(products["usbc"], "500", "1.10"),
                doc_line(products["ldo"], "500", "0.32"),
                doc_line(products["xtal"], "300", "0.75"),
                doc_line(products["led"], "2000", "0.015"),
                doc_line(products["hdr"], "1000", "0.12"),
            ],
            partner_id=suppliers["hqb"]["id"], remark="演示采购-电子元件首批",
        )
    )
    receipts.append(
        create_document(
            "PURCHASE_RECEIPT", days_ago(82), wh_raw["id"],
            [doc_line(products["pcb"], "300", "7.50")],
            partner_id=suppliers["pcb"]["id"], remark="演示采购-PCB 首批",
        )
    )
    receipts.append(
        create_document(
            "PURCHASE_RECEIPT", days_ago(80), wh_raw["id"],
            [doc_line(products["case"], "200", "3.20"), doc_line(products["screw"], "2000", "0.04")],
            partner_id=suppliers["case"]["id"], remark="演示采购-结构件",
        )
    )
    receipts.append(
        create_document(
            "PURCHASE_RECEIPT", days_ago(78), wh_raw["id"],
            [doc_line(products["box"], "300", "1.20"), doc_line(products["tim"], "200", "1.80")],
            partner_id=suppliers["pack"]["id"], remark="演示采购-包装材料",
        )
    )
    # Purchase return: 100 resistors are out of tolerance.
    create_document(
        "PURCHASE_RETURN", days_ago(70), wh_raw["id"],
        [{"product_id": products["res"]["id"], "sku_id": products["res"]["default_sku_id"], "unit_id": products["res"]["base_unit_id"], "quantity": "100", "unit_price": "0.006", "source_line_id": receipts[0]["lines"][0]["id"]}],
        partner_id=suppliers["hqb"]["id"], source_doc_id=receipts[0]["id"], remark="演示采购退货-阻值超差",
    )

    # Recent replenishment keeps the November purchase trend and AP alive.
    create_document(
        "PURCHASE_RECEIPT", days_ago(12), wh_raw["id"],
        [doc_line(products["res"], "2000", "0.0065"), doc_line(products["esp"], "50", "17.50")],
        partner_id=suppliers["hqb"]["id"], remark="演示采购-11月补货",
    )
    create_document(
        "PURCHASE_RECEIPT", days_ago(9), wh_raw["id"],
        [doc_line(products["case"], "30", "3.30"), doc_line(products["box"], "50", "1.25")],
        partner_id=suppliers["case"]["id"], remark="演示采购-11月结构件补货",
    )
    # A draft purchase receipt for the todo/approval demo.
    create_document(
        "PURCHASE_RECEIPT", days_ago(0), wh_raw["id"],
        [doc_line(products["cap"], "1000", "0.028")],
        partner_id=suppliers["hqb"]["id"], remark="演示草稿采购-待提交", submit=False, approve=False,
    )

    # Bills: BOMs for the semi-finished board and two finished products.
    pcba_bom = create_bom(
        products["pcba"], "PCBA-S3 主控板 BOM",
        [
            bom_line(products["pcb"], "1", "0"),
            bom_line(products["esp"], "1", "0.01"),
            bom_line(products["usbc"], "1", "0.01"),
            bom_line(products["ldo"], "1", "0.01"),
            bom_line(products["xtal"], "1", "0.01"),
            bom_line(products["res"], "8", "0.02"),
            bom_line(products["cap"], "4", "0.02"),
            bom_line(products["led"], "1", "0.02"),
            bom_line(products["hdr"], "2", "0.01"),
        ],
        [
            {"seq_no": 10, "operation_type": "OTHER", "name": "SMT 贴片", "work_center": "SMT-1", "cost_mode": "TIME", "run_minutes": "3", "setup_minutes": "10", "cost_rate": "0.8"},
            {"seq_no": 20, "operation_type": "QC", "name": "AOI 与功能测试", "work_center": "TEST-1", "cost_mode": "PIECE", "cost_rate": "1.5"},
        ],
    )
    hub_bom = create_bom(
        products["hub"], "SmartHub-S3 成品 BOM",
        [
            bom_line(products["pcba"], "1", "0"),
            bom_line(products["case"], "1", "0.01"),
            bom_line(products["screw"], "4", "0.02"),
            bom_line(products["tim"], "1", "0"),
            bom_line(products["box"], "1", "0"),
        ],
        [
            {"seq_no": 10, "operation_type": "ASSEMBLY", "name": "整机组装", "work_center": "ASSY-1", "cost_mode": "TIME", "run_minutes": "4", "setup_minutes": "5", "cost_rate": "0.6"},
            {"seq_no": 20, "operation_type": "QC", "name": "烧录与老化测试", "work_center": "TEST-2", "cost_mode": "TIME", "run_minutes": "2", "cost_rate": "0.9"},
            {"seq_no": 30, "operation_type": "PACKING", "name": "包装", "work_center": "PACK-1", "cost_mode": "PIECE", "cost_rate": "0.3"},
        ],
    )
    env_bom = create_bom(
        products["env"], "EnvNode-S3 成品 BOM",
        [
            bom_line(products["pcba"], "1", "0"),
            bom_line(products["case"], "1", "0.01"),
            bom_line(products["box"], "1", "0"),
        ],
        [
            {"seq_no": 10, "operation_type": "ASSEMBLY", "name": "整机组装", "work_center": "ASSY-2", "cost_mode": "TIME", "run_minutes": "3", "setup_minutes": "5", "cost_rate": "0.6"},
            {"seq_no": 20, "operation_type": "QC", "name": "传感器校准", "work_center": "TEST-3", "cost_mode": "TIME", "run_minutes": "2", "cost_rate": "0.9"},
            {"seq_no": 30, "operation_type": "PACKING", "name": "包装", "work_center": "PACK-1", "cost_mode": "PIECE", "cost_rate": "0.3"},
        ],
    )

    produce(products["pcba"], pcba_bom, "100", wh_raw["id"], wh_semi["id"], days_ago(60))
    # Move structural/packaging components into the production (semi) warehouse
    # so the work orders can issue every material from one place.
    create_document(
        "TRANSFER", days_ago(58), wh_raw["id"],
        [
            {"product_id": products["case"]["id"], "sku_id": products["case"]["default_sku_id"], "unit_id": products["case"]["base_unit_id"], "quantity": "110", "target_warehouse_id": wh_semi["id"]},
            {"product_id": products["screw"]["id"], "sku_id": products["screw"]["default_sku_id"], "unit_id": products["screw"]["base_unit_id"], "quantity": "300", "target_warehouse_id": wh_semi["id"]},
            {"product_id": products["tim"]["id"], "sku_id": products["tim"]["default_sku_id"], "unit_id": products["tim"]["base_unit_id"], "quantity": "70", "target_warehouse_id": wh_semi["id"]},
            {"product_id": products["box"]["id"], "sku_id": products["box"]["default_sku_id"], "unit_id": products["box"]["base_unit_id"], "quantity": "120", "target_warehouse_id": wh_semi["id"]},
        ],
        remark="演示调拨-生产备料",
    )
    create_document(
        "TRANSFER", days_ago(48), wh_raw["id"],
        [
            {"product_id": products["case"]["id"], "sku_id": products["case"]["default_sku_id"], "unit_id": products["case"]["base_unit_id"], "quantity": "40", "target_warehouse_id": wh_semi["id"]},
            {"product_id": products["screw"]["id"], "sku_id": products["screw"]["default_sku_id"], "unit_id": products["screw"]["base_unit_id"], "quantity": "100", "target_warehouse_id": wh_semi["id"]},
            {"product_id": products["tim"]["id"], "sku_id": products["tim"]["default_sku_id"], "unit_id": products["tim"]["base_unit_id"], "quantity": "20", "target_warehouse_id": wh_semi["id"]},
            {"product_id": products["box"]["id"], "sku_id": products["box"]["default_sku_id"], "unit_id": products["box"]["base_unit_id"], "quantity": "40", "target_warehouse_id": wh_semi["id"]},
        ],
        remark="演示调拨-生产备料二期",
    )
    produce(products["hub"], hub_bom, "60", wh_semi["id"], wh_fg["id"], days_ago(50))
    produce(products["env"], env_bom, "40", wh_semi["id"], wh_fg["id"], days_ago(45))
    # Extra semi-finished boards feed the in-progress order.
    produce(products["pcba"], pcba_bom, "30", wh_raw["id"], wh_semi["id"], days_ago(12))
    # One in-progress order and one draft for the todo/board views.
    produce(products["hub"], hub_bom, "20", wh_semi["id"], wh_fg["id"], days_ago(3), issue=True, complete=False)
    # A released order with unissued materials, so the issue flow can be tried
    # with enough stock.
    produce(products["hub"], hub_bom, "2", wh_semi["id"], wh_fg["id"], days_ago(0), issue=False, complete=False)
    draft_date = days_ago(-2)
    draft_orders = api.data("GET", f"/api/v1/work-orders?product_id={products['env']['id']}&page_size=100") or []
    if not any(
        order.get("status") == "DRAFT"
        and abs(float(order.get("planned_qty") or 0) - 15) < 0.000001
        and (order.get("planned_start") or "")[:10] == draft_date
        for order in draft_orders
    ):
        api.data(
            "POST", "/api/v1/work-orders",
            {"product_id": products["env"]["id"], "bom_id": env_bom["id"], "planned_qty": "15", "warehouse_id": wh_semi["id"], "planned_start": draft_date, "planned_end": days_ago(-5), "remark": "演示计划-待下达"},
        )

    # Move finished units to the store and run the counter.
    create_document(
        "TRANSFER", days_ago(35), wh_fg["id"],
        [{"product_id": products["hub"]["id"], "sku_id": products["hub"]["default_sku_id"], "unit_id": products["hub"]["base_unit_id"], "quantity": "10", "target_warehouse_id": wh_store["id"]},
         {"product_id": products["env"]["id"], "sku_id": products["env"]["default_sku_id"], "unit_id": products["env"]["base_unit_id"], "quantity": "5", "target_warehouse_id": wh_store["id"]}],
        remark="演示调拨-成品仓到门店",
    )

    # B2B sales: orders, deliveries and a return.
    order_east = create_document(
        "SALES_ORDER", days_ago(40), wh_fg["id"],
        [{"product_id": products["hub"]["id"], "sku_id": products["hub"]["default_sku_id"], "unit_id": products["hub"]["base_unit_id"], "quantity": "20", "unit_price": "420.00"}],
        partner_id=customers["east"]["id"], remark="演示销售订单-华东智控",
    )
    delivery_east = create_document(
        "SALES_DELIVERY", days_ago(38), wh_fg["id"],
        [{"product_id": products["hub"]["id"], "sku_id": products["hub"]["default_sku_id"], "unit_id": products["hub"]["base_unit_id"], "quantity": "20", "unit_price": "420.00", "source_line_id": order_east["lines"][0]["id"]}],
        partner_id=customers["east"]["id"], source_doc_id=order_east["id"], remark="演示销售出库-华东智控",
    )
    order_sz = create_document(
        "SALES_ORDER", days_ago(30), wh_fg["id"],
        [{"product_id": products["env"]["id"], "sku_id": products["env"]["default_sku_id"], "unit_id": products["env"]["base_unit_id"], "quantity": "15", "unit_price": "260.00"}],
        partner_id=customers["sz"]["id"], remark="演示销售订单-深圳绿联",
    )
    delivery_sz = create_document(
        "SALES_DELIVERY", days_ago(28), wh_fg["id"],
        [{"product_id": products["env"]["id"], "sku_id": products["env"]["default_sku_id"], "unit_id": products["env"]["base_unit_id"], "quantity": "15", "unit_price": "260.00", "source_line_id": order_sz["lines"][0]["id"]}],
        partner_id=customers["sz"]["id"], source_doc_id=order_sz["id"], remark="演示销售出库-深圳绿联",
    )
    order_hk = create_document(
        "SALES_ORDER", days_ago(20), wh_fg["id"],
        [{"product_id": products["hub"]["id"], "sku_id": products["hub"]["default_sku_id"], "unit_id": products["hub"]["base_unit_id"], "quantity": "10", "unit_price": "450.00"}],
        partner_id=customers["hk"]["id"], remark="演示销售订单-香港环宇",
    )
    delivery_hk = create_document(
        "SALES_DELIVERY", days_ago(18), wh_fg["id"],
        [{"product_id": products["hub"]["id"], "sku_id": products["hub"]["default_sku_id"], "unit_id": products["hub"]["base_unit_id"], "quantity": "10", "unit_price": "450.00", "source_line_id": order_hk["lines"][0]["id"]}],
        partner_id=customers["hk"]["id"], source_doc_id=order_hk["id"], remark="演示销售出库-香港环宇",
    )
    create_document(
        "SALES_RETURN", days_ago(10), wh_fg["id"],
        [{"product_id": products["hub"]["id"], "sku_id": products["hub"]["default_sku_id"], "unit_id": products["hub"]["base_unit_id"], "quantity": "2", "unit_price": "420.00", "source_line_id": delivery_east["lines"][0]["id"]}],
        partner_id=customers["east"]["id"], source_doc_id=delivery_east["id"], remark="演示销售退货-外观不良",
    )

    # Accounts must exist before retail approval: the settlement auto-matches
    # CASH/WECHAT/ALIPAY/BANK and records the money in the fund ledger.
    cash = ensure_account("现金账户", "CASH", "50000")
    bank = ensure_account("工商银行基本户", "BANK", "200000")
    wechat = ensure_account("微信收款", "WECHAT", "10000")
    alipay = ensure_account("支付宝收款", "ALIPAY", "10000")

    # Counter sales and a refund.
    retail1 = create_document(
        "RETAIL_SALE", days_ago(6), wh_store["id"],
        [{"product_id": products["hub"]["id"], "sku_id": products["hub"]["default_sku_id"], "unit_id": products["hub"]["base_unit_id"], "quantity": "2", "unit_price": "499.00"},
         {"product_id": products["env"]["id"], "sku_id": products["env"]["default_sku_id"], "unit_id": products["env"]["base_unit_id"], "quantity": "1", "unit_price": "329.00"}],
        payment_method="WECHAT", remark="演示零售-微信",
    )
    create_document(
        "RETAIL_SALE", days_ago(2), wh_store["id"],
        [{"product_id": products["hub"]["id"], "sku_id": products["hub"]["default_sku_id"], "unit_id": products["hub"]["base_unit_id"], "quantity": "1", "unit_price": "499.00"}],
        payment_method="CASH", remark="演示零售-现金",
    )
    create_document(
        "RETAIL_RETURN", days_ago(1), wh_store["id"],
        [{"product_id": products["hub"]["id"], "sku_id": products["hub"]["default_sku_id"], "unit_id": products["hub"]["base_unit_id"], "quantity": "1", "unit_price": "499.00", "source_line_id": retail1["lines"][0]["id"]}],
        source_doc_id=retail1["id"], payment_method="WECHAT", remark="演示零售退货",
    )

    # Inventory operations: scrap, sample, stocktake entry and an adjustment.
    create_document(
        "OTHER_OUT", days_ago(8), wh_raw["id"],
        [{"product_id": products["res"]["id"], "sku_id": products["res"]["default_sku_id"], "unit_id": products["res"]["base_unit_id"], "quantity": "50", "unit_price": "0"}],
        remark="演示其他出库-研发损耗",
    )
    create_document(
        "OTHER_IN", days_ago(4), wh_raw["id"],
        [{"product_id": products["res"]["id"], "sku_id": products["res"]["default_sku_id"], "unit_id": products["res"]["base_unit_id"], "quantity": "100", "unit_price": "0.006"}],
        remark="演示其他入库-研发余料退回",
    )
    create_document(
        "STOCKTAKE_ENTRY", days_ago(5), wh_raw["id"],
        [{"product_id": products["res"]["id"], "sku_id": products["res"]["default_sku_id"], "unit_id": products["res"]["base_unit_id"], "counted_quantity": "4000"}],
        remark="演示盘点录入-电阻",
    )
    create_document(
        "STOCKTAKE_ADJUST", days_ago(5), wh_raw["id"],
        [{"product_id": products["cap"]["id"], "sku_id": products["cap"]["default_sku_id"], "unit_id": products["cap"]["base_unit_id"], "counted_quantity": "2950"}],
        remark="演示盘点调整-电容损耗",
    )

    # Finance: receipts/payments with allocations, a transfer and a draft.
    create_payment("RECEIPT", bank["id"], "5000.00", days_ago(25), partner_id=customers["east"]["id"], allocations=[{"bill_id": delivery_east["id"], "amount": "5000.00"}], remark="演示收款-华东智控")
    create_payment("RECEIPT", wechat["id"], "3900.00", days_ago(15), partner_id=customers["sz"]["id"], allocations=[{"bill_id": delivery_sz["id"], "amount": "3900.00"}], remark="演示收款-深圳绿联")
    create_payment("PAYMENT", bank["id"], "2250.00", days_ago(20), partner_id=suppliers["pcb"]["id"], allocations=[{"bill_id": receipts[1]["id"], "amount": "2250.00"}], remark="演示付款-PCB")
    create_payment("TRANSFER_FUND", bank["id"], "10000.00", days_ago(12), target_account_id=cash["id"], remark="演示资金转账-备用金")
    create_payment("RECEIPT", alipay["id"], "1000.00", days_ago(0), partner_id=customers["cd"]["id"], approve=False, remark="演示草稿收款-待审核")

    # Customer-specific prices and one submitted sales order for the todo board.
    existing_prices = get_all("/api/v1/partner-prices")
    price_keys = {(row["partner_id"], row["product_id"], float(row["min_qty"])) for row in existing_prices}
    price_specs = [
        (customers["east"], "0", "420.00"),
        (customers["sz"], "0", "260.00"),
        (customers["hk"], "0", "450.00"),
        (customers["east"], "10", "400.00"),
    ]
    for customer, min_qty, price in price_specs:
        key = (customer["id"], products["hub"]["id"], float(min_qty))
        if key in price_keys:
            continue
        api.data(
            "POST", "/api/v1/partner-prices",
            {"partner_id": customer["id"], "product_id": products["hub"]["id"], "sku_id": products["hub"]["default_sku_id"], "min_qty": min_qty, "price": price, "enabled": True},
        )
    submitted_order = create_document(
        "SALES_ORDER", days_ago(0), wh_fg["id"],
        [{"product_id": products["hub"]["id"], "sku_id": products["hub"]["default_sku_id"], "unit_id": products["hub"]["base_unit_id"], "quantity": "5", "unit_price": "420.00"}],
        partner_id=customers["cd"]["id"], remark="演示待审核销售订单", submit=True, approve=False,
    )

    # Demo users for the seeded roles (password must be reset by admin).
    roles = {row["code"]: row for row in get_all("/api/v1/roles")}
    users = [
        ("sales01", "销售一组", ["sales"]),
        ("purchase01", "采购一组", ["purchasing"]),
        ("finance01", "财务一组", ["finance"]),
        ("warehouse01", "仓库一组", ["warehouse"]),
        ("production01", "生产一组", ["production"]),
        ("cashier01", "零售店员", ["cashier"]),
    ]
    existing_users = {row["login_name"] for row in get_all("/api/v1/users")}
    for login, display, role_codes in users:
        if login in existing_users:
            continue
        api.data(
            "POST", "/api/v1/users",
            {
                "login_name": login,
                "password": "StockForge@2026",
                "display_name": display,
                "role_ids": [roles[code]["id"] for code in role_codes if code in roles],
                "status": 1,
            },
        )

    summary = api.data("GET", "/api/v1/partner-prices?page_size=1")
    print("seed complete")
    print("  products:", len(products))
    print("  customers:", len(customers), "suppliers:", len(suppliers))
    print("  purchase receipts:", len(receipts))
    print("  deliveries:", 3, "retail:", 2, "returns:", 2)
    print("  pending sales order:", submitted_order["id"])
    print("  prices:", summary)
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except Exception as error:  # noqa: BLE001 - CLI boundary
        print("seed failed:", error, file=sys.stderr)
        raise
