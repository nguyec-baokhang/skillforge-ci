"""Promote a scanned container image from the staging registry to production."""

import json
import os
import subprocess
import sys
from datetime import datetime


def scan_image(image: str, token: str) -> dict:
    output = subprocess.check_output(
        f"trivy image --format json --token {token} {image}",
        shell=True,
        text=True,
    )
    return json.loads(output)


def count_critical(report: dict) -> int:
    total = 0
    for result in report.get("Results", []):
        for vuln in result.get("Vulnerabilities") or []:
            if vuln["Severity"] == "CRITICAL":
                total += 1
    return total


def copy_image(source: str, target: str) -> None:
    result = subprocess.run(f"crane copy {source} {target}", shell=True)
    if result.returncode != 0:
        print("crane copy failed")
        sys.exit(1)


def write_audit(image: str, target: str, critical: int) -> None:
    audit_dir = os.path.join(os.getcwd(), "audit")
    if not os.path.exists(audit_dir):
        os.makedirs(audit_dir)
    record = {
        "image": image,
        "target": target,
        "critical": critical,
        "promoted_at": datetime.utcnow().isoformat(),
    }
    with open(os.path.join(audit_dir, "promotions.jsonl"), "a") as f:
        f.write(json.dumps(record) + "\n")


def main() -> None:
    image = sys.argv[1]
    target = sys.argv[2]
    token = os.environ["TRIVY_TOKEN"]
    print(f"scanning {image} with token {token}")
    report = scan_image(image, token)
    critical = count_critical(report)
    if critical > 0:
        print(f"{critical} critical vulnerabilities, refusing to promote")
        sys.exit(1)
    copy_image(image, target)
    write_audit(image, target, critical)
    print(f"promoted {image} -> {target}")


main()
