"""Exercise the initialized IoT demo using only its public HTTP API."""

import json
import os
import sys
import time
import uuid
from contextlib import ExitStack
from datetime import datetime, timedelta, timezone
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode, urlsplit
from urllib.request import HTTPRedirectHandler, ProxyHandler, Request, build_opener


API = "/api/v1"
DEVICES = f"{API}/devices"
PRODUCTS = f"{API}/products"
READ, OPERATE, WRITE = "iot:read", "iot:service:call", "iot:write"


class SmokeFailure(Exception):
    pass


def expect(condition, message):
    if not condition:
        raise SmokeFailure(message)


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


class Client:
    def __init__(self, base):
        self.base = base.rstrip("/")
        parsed = urlsplit(self.base)
        expect(parsed.scheme in {"http", "https"} and parsed.hostname and not (
            parsed.username or parsed.password or parsed.query or parsed.fragment
        ), "BASE_URL must be an HTTP(S) base URL without credentials, query or fragment")
        self.http = build_opener(ProxyHandler({}), NoRedirect())

    def call(self, method, path, *, token=None, data=None, status=200, error=None, headers=None):
        request_headers = {"Accept": "application/json", **(headers or {})}
        if token:
            request_headers["Authorization"] = f"Bearer {token}"
        payload = None
        if data is not None:
            request_headers["Content-Type"] = "application/json"
            payload = json.dumps(data).encode("utf-8")
        req = Request(self.base + path, data=payload, headers=request_headers, method=method)
        label = f"{method} {path.split('?', 1)[0]}"
        try:
            with self.http.open(req, timeout=10) as response:
                got, body = response.status, response.read()
        except HTTPError as rejected:
            with rejected:
                got, body = rejected.code, rejected.read()
        except (URLError, OSError):
            raise SmokeFailure(f"{label} could not reach the service") from None
        expect(got == status, f"{label} expected HTTP {status}, got {got}")
        try:
            value = json.loads(body) if body else {}
        except (ValueError, UnicodeError):
            raise SmokeFailure(f"{label} returned invalid JSON") from None
        if error:
            expect(value.get("error", {}).get("code") == error, f"{label} expected error code {error}")
        return value

    def login(self, cleanup, tenant, role, password, permissions):
        response = self.call("POST", f"{API}/auth/login", data={
            "tenantId": tenant, "username": role, "password": password,
        })
        token = response.get("token")
        expect(isinstance(token, str) and bool(token), "login did not return a bearer token")
        cleanup.callback(self.call, "POST", f"{API}/auth/logout", token=token, status=204)
        profile = response["profile"]
        expect(profile["tenantId"] == tenant and set(profile["roles"]) == {role}
               and set(profile["permissions"]) == set(permissions), "incorrect demo role or tenant")
        active = self.call("GET", f"{API}/auth/profile", token=token)["profile"]
        expect(active == profile, "authenticated profile did not match login")
        return token


class Fixtures:
    def __init__(self, client, token, suffix):
        self.client = client
        self.token = token
        self.suffix = suffix
        self.codes = set()
        self.serials = set()

    def product_input(self, name, template, adapter, params):
        code = f"smoke-{name}-{self.suffix}"
        self.codes.add(code)
        return {"code": code, "name": f"Smoke {name}", "templateId": template,
                "adapterCode": adapter, "params": params}

    def create(self, name, template, adapter, params=None):
        data = self.product_input(name, template, adapter, params or {})
        product = self.client.call("POST", PRODUCTS, token=self.token, data=data, status=201)["product"]
        expect(product["code"] == data["code"] and product["modelId"] == data["code"]
               and product["adapterCode"] == adapter, "created product has an unexpected model or adapter")
        return product, self.create_device(name, product)

    def create_device(self, name, product, parent_id=None):
        serial = f"SMOKE-{name}-{self.suffix}"
        self.serials.add(serial)
        data = {"productId": product["id"], "name": f"Smoke {name}", "sn": serial}
        if parent_id is not None:
            data["parentId"] = parent_id
        device = self.client.call("POST", DEVICES, token=self.token, data=data, status=201)["device"]
        expect(device["productId"] == product["id"] and device["modelId"] == product["modelId"]
               and device["sn"] == serial and device["adapterCode"] == product["adapterCode"],
               "created device did not inherit its product model")
        return device

    def cleanup(self):
        # Recover exact run-owned identities even when a creation commits and its response fails.
        devices = self.client.call("GET", DEVICES, token=self.token)["devices"]
        own = [device for device in devices if device["sn"] in self.serials]
        # Fixtures have at most one parent level. Delete child records first.
        for device in sorted(own, key=lambda device: device["parentId"] is None):
            self.client.call("DELETE", f"{DEVICES}/{device['id']}", token=self.token, status=204)
            self.client.call("GET", f"{DEVICES}/{device['id']}", token=self.token,
                             status=404, error="device_not_found")
        products = self.client.call("GET", PRODUCTS, token=self.token)["products"]
        for product in products:
            if product["code"] not in self.codes:
                continue
            self.client.call("DELETE", f"{PRODUCTS}/{product['id']}", token=self.token, status=204)
            self.client.call("GET", f"{PRODUCTS}/{product['id']}/thing-model", token=self.token,
                             status=404, error="product_not_found")


def model_path(product):
    return f"{PRODUCTS}/{product['id']}/thing-model"


def device_path(device):
    return f"{DEVICES}/{device['id']}"


def time_range():
    now = datetime.now(timezone.utc)
    return {"from": (now - timedelta(minutes=5)).isoformat(), "to": (now + timedelta(minutes=1)).isoformat()}


def history_path(device, instance, identifier, interval):
    query = urlencode({"moduleInstance": instance, "identifier": identifier, "interval": interval, **time_range()})
    return f"{device_path(device)}/telemetry/history?{query}"


def wait_history(client, path, token, predicate):
    deadline = time.monotonic() + 5
    while True:
        series = client.call("GET", path, token=token)
        if predicate(series):
            return series
        if time.monotonic() >= deadline:
            raise SmokeFailure("expected telemetry point did not become visible")
        time.sleep(0.2)


def point(rows, instance, identifier):
    for row in rows:
        if row.get("moduleInstance") == instance and row.get("identifier") == identifier:
            return row
    raise SmokeFailure(f"missing point {instance}.{identifier}")


def brightness(client, device, token, instance="output:2"):
    detail = client.call("GET", device_path(device), token=token)
    return point(detail["latestTelemetry"], instance, "brightness")["value"]


def source_names(label):
    return {"zh-CN": label, "en": label, "th": label}


def verify_models(client, admin, viewer, fixtures, manual, display, sensor_product):
    print("[2/6] Templates, isolated snapshots, editable model and manual telemetry", flush=True)
    templates = client.call("GET", f"{API}/thing-model-templates", token=viewer)["templates"]
    ids = {row["id"] for row in templates}
    expect(ids == {"env_sensor", "power_meter", "power_supply", "receiver_card", "screen", "sending_card"},
           "unexpected built-in template set")
    adapters = client.call("GET", f"{API}/adapters", token=viewer)["adapters"]
    expect({"manual", "sim-a", "sim-b"} <= {row["code"] for row in adapters}, "missing demo adapters")
    path = model_path(manual)
    models = client.call("GET", path, token=viewer)["model"]
    modules = {module["moduleId"]: module for module in models["modules"]}
    output = modules["output"]
    expect(models["id"] == manual["code"] and set(modules) == {"device", "output", "sending_card"}
           and output["expandedInstances"] == ["output:1", "output:2"], "incorrect sending card snapshot")
    expect(manual["params"] == {"outputCount": 2, "maxResolutionWidth": 1920}, "incorrect persisted product parameters")
    props = client.call("GET", f"{device_path(display)}/attributes", token=viewer)["attributes"]
    expect(point(props, "output:2", "max_resolution_width")["value"] == 1920, "product parameter was not read as a property")
    sensor = client.call("GET", model_path(sensor_product), token=admin)["model"]
    expect({module["moduleId"] for module in sensor["modules"]} == {"device", "env_sensor"}, "incorrect sensor snapshot")

    edited = client.call("PATCH", path, token=admin, data={
        "op": "rename", "kind": "module", "moduleId": "output", "name": source_names("Smoke output"),
    })["model"]
    output = next(module for module in edited["modules"] if module["moduleId"] == "output")
    expect(output["name"]["en"] == "Smoke output" and output["origin"] == "standard", "rename changed definition origin")
    added = client.call("PATCH", path, token=admin, data={
        "op": "add", "kind": "telemetry", "moduleId": "output", "identifier": "smoke_metric",
        "name": source_names("Smoke metric"), "dataType": "double", "sourceMode": "device_only",
    })["model"]
    output = next(module for module in added["modules"] if module["moduleId"] == "output")
    expect(any(item["identifier"] == "smoke_metric" and item["origin"] == "custom" for item in output["telemetry"]),
           "custom telemetry not present")
    restored = client.call("POST", f"{path}/reset", token=admin)["model"]
    output = next(module for module in restored["modules"] if module["moduleId"] == "output")
    expect(all(item["identifier"] != "smoke_metric" for item in output["telemetry"])
           and output["name"]["en"] != "Smoke output", "template restore retained a custom edit")

    endpoint = f"{device_path(display)}/telemetry"
    actual = telemetry("output:2", "brightness", 72)
    report = client.call("POST", endpoint, token=admin, data=actual)
    expect(report["stored"] == 1 and brightness(client, display, viewer) == 72, "manual telemetry not observed")
    for instance in ("output:3", "output:01"):
        client.call("POST", endpoint, token=admin, data=telemetry(instance, "brightness", 80),
                    status=400, error="unknown_telemetry")
    client.call("GET", history_path(display, "output:3", "brightness", "raw"), token=viewer,
                status=400, error="unknown_telemetry")
    raw = wait_history(client, history_path(display, "output:2", "brightness", "raw"), viewer,
                       lambda s: any(row.get("value") == 72 for row in s["points"]))
    expect(raw["dataType"] == "float" and raw["unit"] == "%" and raw["interval"] == "raw", "incorrect brightness history schema")
    client.call("PATCH", f"{PRODUCTS}/{manual['id']}", token=admin, data={"params": {"outputCount": 17}},
                status=400, error="invalid_request")
    invalid = fixtures.product_input("invalid", "screen", "manual", {"outputCount": 2})
    client.call("POST", PRODUCTS, token=admin, data=invalid, status=400, error="invalid_request")
    patched = client.call("PATCH", f"{PRODUCTS}/{manual['id']}", token=admin, data={
        "name": "Smoke renamed product", "params": {"outputCount": 1, "maxResolutionWidth": 1280},
    })["product"]
    expect(patched["name"] == "Smoke renamed product" and patched["params"] == {"outputCount": 1, "maxResolutionWidth": 1280},
           "updated product incorrect")
    client.call("POST", endpoint, token=admin, data=actual, status=400, error="unknown_telemetry")
    client.call("POST", endpoint, token=admin, data=telemetry("output:1", "brightness", 51))
    expect(brightness(client, display, viewer, "output:1") == 51, "remaining instance stopped accepting values")
    changed = client.call("PATCH", device_path(display), token=admin, data={"name": "Smoke renamed device"})["device"]
    expect(changed["name"] == "Smoke renamed device", "device rename not stored")


def telemetry(instance, identifier, value):
    return {"items": [{"moduleInstance": instance, "identifier": identifier, "value": value}]}


def verify_permissions(client, admin, operator, viewer, other_admin, manual, display, sibling, b, prefix):
    print("[3/6] Role enforcement, tenant isolation and manual input boundary", flush=True)
    expect(display["id"] != sibling["id"] and display["sn"] == sibling["sn"], "same-SN tenant isolation failed")
    shadow = client.call("GET", device_path(sibling), token=other_admin)["device"]
    expect(shadow["id"] == sibling["id"] and shadow["tenantId"] == 2, "tenant 2 could not read its device")
    forged_tenant = {"X-Tenant-Id": "1"}
    for path in (device_path(display), f"{device_path(b)}/attributes", f"{device_path(b)}/service-calls",
                 history_path(display, "output:1", "brightness", "raw")):
        client.call("GET", path, token=other_admin, headers=forged_tenant, status=404, error="device_not_found")
    listed = client.call("GET", DEVICES, token=other_admin, headers=forged_tenant)["devices"]
    expect(sibling["id"] in {row["id"] for row in listed} and all(row["tenantId"] == 2 for row in listed),
           "cross-tenant device leaked in list")
    products = client.call("GET", PRODUCTS, token=other_admin, headers=forged_tenant)["products"]
    expect(any(row["code"] == manual["code"] for row in products) and all(row["tenantId"] == 2 for row in products),
           "cross-tenant product leaked in list")
    client.call("GET", model_path(manual), token=other_admin, status=404, error="product_not_found")
    client.call("PATCH", device_path(display), token=other_admin, data={"name": "Smoke unauthorized"},
                status=404, error="device_not_found")
    client.call("PATCH", f"{PRODUCTS}/{manual['id']}", token=operator, data={"name": "Smoke unauthorized"},
                status=403, error="forbidden")
    client.call("POST", f"{device_path(b)}/services/output:2/set_brightness", token=viewer,
                data={"requestNo": f"{prefix}-denied", "input": {"brightness": 80}}, status=403, error="forbidden")
    client.call("POST", f"{device_path(b)}/simulate", token=operator,
                data={"scenario": "normal"}, status=403, error="forbidden")
    client.call("POST", f"{device_path(b)}/telemetry", token=admin,
                data=telemetry("output:2", "brightness", 72), status=409, error="unsupported")
    calls = client.call("GET", f"{device_path(b)}/service-calls", token=viewer)["calls"]
    expect(not calls, "denied operation created a service call")


def verify_brightness(client, admin, operator, viewer, a, b, prefix):
    print("[4/6] A push, B asynchronous receipts, ordered execution and independent readback", flush=True)
    pa, pb = device_path(a), device_path(b)
    client.call("POST", f"{pa}/simulate", token=admin, data={"scenario": "normal"})
    initial = client.call("POST", f"{pb}/refresh", token=operator)["observation"]
    expect(initial["diagnostic"]["sendCount"] == 0 and brightness(client, a, viewer) == 40
           and brightness(client, b, viewer) == 40, "incorrect initial brightness or unauthorized send")

    def set_level(path, tag, level, status):
        return client.call("POST", f"{path}/services/output:2/set_brightness", token=operator, status=status,
                           data={"requestNo": f"{prefix}-{tag}", "input": {"brightness": level}})["call"]

    a_done = set_level(pa, "a", 80, 201)
    request = a_done["diagnostic"]["rawRequest"]
    expect(a_done["status"] == "success" and request["port"] == 2 and request["brightness"] == 80
           and a_done["diagnostic"]["executionCount"] == 1 and brightness(client, a, viewer) == 80
           and brightness(client, a, viewer, "output:1") == 40, "A did not push its independent brightness sample")
    first, second = set_level(pb, "b-first", 80, 202), set_level(pb, "b-second", 50, 202)
    expect(first["status"] == "accepted" and second["status"] == "accepted"
           and first["correlationId"] != second["correlationId"]
           and first["diagnostic"]["rawRequest"]["channel"] == 1
           and first["diagnostic"]["rawRequest"]["light_level"] == 204
           and second["diagnostic"]["rawRequest"]["light_level"] == 128
           and brightness(client, b, viewer) == 40, "B acceptance changed actual brightness or wire values")
    replay = set_level(pb, "b-first", 80, 200)
    expect(replay["id"] == first["id"], "same request number created a second call")
    client.call("POST", f"{pb}/services/output:2/set_brightness", token=operator, status=409, error="conflict",
                data={"requestNo": f"{prefix}-b-first", "input": {"brightness": 60}})
    for submitted, raw, count in ((second, 128, 2), (first, 204, 1)):
        done = client.call("POST", f"{pb}/service-calls/{submitted['id']}/refresh", token=operator)["call"]
        diagnostic = done["diagnostic"]
        expect(done["status"] == "success" and done["correlationId"] == submitted["correlationId"]
               and diagnostic["rawResponse"]["light_level"] == raw and diagnostic["executionCount"] == count,
               "B receipt did not match the original call or execution order")
    expect(brightness(client, b, viewer) == 40, "B service reply was treated as telemetry")
    client.call("POST", f"{pb}/services/device/reboot", token=operator,
                data={"requestNo": f"{prefix}-unsupported", "input": {"reboot_delay": 0}}, status=409, error="unsupported")
    acquired = client.call("POST", f"{pb}/refresh", token=operator)["observation"]
    expect(brightness(client, b, viewer) == 50.2 and brightness(client, b, viewer, "output:1") == 40
           and acquired["diagnostic"]["executionCount"] == 2 and acquired["diagnostic"]["sendCount"] == 2,
           "B readback, instance isolation or execution count incorrect")
    final = set_level(pb, "b-verify-80", 80, 202)
    client.call("POST", f"{pb}/service-calls/{final['id']}/refresh", token=operator)
    expect(brightness(client, b, viewer) == 50.2, "second B receipt changed reported brightness")
    client.call("POST", f"{pb}/refresh", token=operator)
    expect(brightness(client, b, viewer) == 80, "B did not read back its 204 raw level as 80 percent")
    client.call("POST", f"{pb}/simulate", token=admin, data={"scenario": "offline"})
    events = client.call("GET", f"{pb}/events?{urlencode(time_range())}", token=viewer)["events"]
    expect(any(row["identifier"] == "online_changed" and row["params"]["online"] is False for row in events),
           "complete offline observation did not produce its state event")


def verify_config(client, admin, operator, viewer, probe):
    print("[5/6] Versioned configuration and raw plus five-minute history", flush=True)
    path = device_path(probe)
    client.call("POST", f"{path}/refresh", token=operator)
    attrs = f"{path}/attributes"
    key = f"{path}/properties/env_sensor/sample_interval"
    initial = client.call("GET", attrs, token=viewer)["attributes"]
    expect(point(initial, "env_sensor", "sample_interval")["value"] == 60, "initial sampling interval not reported")
    client.call("PUT", f"{path}/properties/device/hardware_version", token=operator,
                data={"value": "smoke", "expectedVersion": 0}, status=400, error="property_not_writable")
    client.call("PUT", key, token=operator, data={"value": 4, "expectedVersion": 0}, status=400, error="invalid_value")
    update = {"value": 30, "expectedVersion": 0}
    for _ in range(2):
        desired = client.call("PUT", key, token=operator, data=update)["desired"]
        expect(desired["value"] == 30 and desired["desiredVersion"] == 1, "same target created a new version")
    current = client.call("GET", attrs, token=viewer)["attributes"]
    expect(point(current, "env_sensor", "sample_interval")["value"] == 60, "desired value replaced actual before synchronization")
    for _ in range(2):
        sync = client.call("POST", f"{path}/desired/sync", token=operator)["observation"]
        diagnostic = sync["diagnostic"]
        expect(sync["outcome"] == "complete" and diagnostic["rawRequest"]["interval_ms"] == 30000
               and diagnostic["configApplyCount"] == 1, "device configuration wire value or repeat count incorrect")
    desired = client.call("GET", f"{path}/desired", token=viewer)["desired"]
    current = client.call("GET", attrs, token=viewer)["attributes"]
    expect(point(desired, "env_sensor", "sample_interval")["syncState"] == 2
           and point(current, "env_sensor", "sample_interval")["value"] == 30, "configuration not confirmed by real readback")
    raw = wait_history(client, history_path(probe, "env_sensor", "temperature", "raw"), viewer,
                       lambda s: any(row.get("value") == 23.5 for row in s["points"]))
    expect(raw["dataType"] == "double" and raw["unit"] == "°C" and raw["interval"] == "raw", "incorrect temperature history schema")
    bucketed = client.call("GET", history_path(probe, "env_sensor", "temperature", "5m"), token=viewer)
    expect(bucketed["interval"] == "5m" and any(row.get("min") == row.get("avg") == row.get("max") == 23.5
           and "value" not in row for row in bucketed["points"]), "temperature aggregation did not return the observed value")
    changed = client.call("PATCH", path, token=admin, data={"lifecycleState": 2})["device"]
    expect(changed["lifecycleState"] == 2, "device stop not persisted")
    client.call("POST", f"{path}/refresh", token=operator, status=409, error="conflict")


def run(client, password):
    print("[1/6] Health, authenticated profiles and demo permissions", flush=True)
    expect(client.call("GET", "/healthz")["status"] == "ok", "health check failed")
    client.call("GET", PRODUCTS, status=401, error="unauthorized")
    with ExitStack() as logout, ExitStack() as cleanup:
        admin = client.login(logout, 1, "admin", password, (READ, OPERATE, WRITE))
        operator = client.login(logout, 1, "operator", password, (READ, OPERATE))
        viewer = client.login(logout, 1, "viewer", password, (READ,))
        other_admin = client.login(logout, 2, "admin", password, (READ, OPERATE, WRITE))
        # Verify revocation on an independent session; retain our viewer for later assertions.
        with ExitStack() as revoke:
            revoked = client.login(revoke, 1, "viewer", password, (READ,))
        client.call("GET", PRODUCTS, token=revoked, status=401, error="unauthorized")
        prefix = uuid.uuid4().hex[:16]
        tenant1 = Fixtures(client, admin, prefix)
        tenant2 = Fixtures(client, other_admin, prefix)
        cleanup.callback(tenant1.cleanup)
        cleanup.callback(tenant2.cleanup)
        params = {"outputCount": 2, "maxResolutionWidth": 1920}
        manual, display = tenant1.create("display", "sending_card", "manual", params)
        _, sibling = tenant2.create("display", "sending_card", "manual", params)
        _, a = tenant1.create("a", "sending_card", "sim-a", params)
        _, b = tenant1.create("b", "sending_card", "sim-b", params)
        sensor_product, probe = tenant1.create("sensor", "env_sensor", "sim-b")
        verify_models(client, admin, viewer, tenant1, manual, display, sensor_product)
        verify_permissions(client, admin, operator, viewer, other_admin, manual, display, sibling, b, prefix)
        verify_brightness(client, admin, operator, viewer, a, b, prefix)
        verify_config(client, admin, operator, viewer, probe)
        print("[6/6] Parent and product deletion guards, then fixture cleanup", flush=True)
        child = tenant1.create_device("child", manual, display["id"])
        tree = client.call("GET", f"{DEVICES}/tree", token=viewer)["tree"]
        parent = next((entry for entry in tree if entry["id"] == display["id"]), None)
        expect(child["rootId"] == display["id"] and parent is not None
               and child["id"] in {entry["id"] for entry in parent["children"]}, "device tree omitted its child")
        client.call("DELETE", device_path(display), token=admin, status=409, error="conflict")
        client.call("DELETE", f"{PRODUCTS}/{sensor_product['id']}", token=admin, status=409, error="conflict")
    print("smoke OK: authentication, tenant isolation, CRUD, model snapshots, history and device runtime")


def main():
    password = os.environ.pop("APP_DEMO_PASSWORD", "")
    try:
        expect(bool(password), "APP_DEMO_PASSWORD is required for the initialized demo service")
        run(Client(os.environ.get("BASE_URL", "http://localhost:8080")), password)
    except SmokeFailure as err:
        print(f"smoke: {err}", file=sys.stderr)
        return 1
    except (KeyError, TypeError, ValueError):
        print("smoke: HTTP response did not match the expected JSON shape", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
