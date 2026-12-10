import os
import json
import re

def to_camel_case(snake_str):
    components = re.split(r'[^a-zA-Z0-9]', snake_str)
    camel = "".join(x.title() for x in components if x)
    if camel and camel[0].isdigit():
        camel = "Num" + camel
    return camel

def infer_type(val, key_name, global_structs, struct_name_prefix=""):
    if val is None:
        return "interface{}"
    if isinstance(val, bool):
        return "bool"
    if isinstance(val, int):
        return "int"
    if isinstance(val, float):
        return "float64"
    if isinstance(val, str):
        return "string"
    if isinstance(val, list):
        if len(val) == 0:
            return "[]interface{}"
        elem_type = infer_type(val[0], key_name, global_structs, struct_name_prefix)
        return "[]" + elem_type
    if isinstance(val, dict):
        struct_name = struct_name_prefix + to_camel_case(key_name) + "Struct"
        if struct_name not in global_structs:
            global_structs[struct_name] = {}
        # Merge dict keys
        for k, v in val.items():
            field_type = infer_type(v, k, global_structs, struct_name)
            
            camel_k = to_camel_case(k)
            # if camel_k is empty (e.g. key was ""), fallback
            if not camel_k: camel_k = "Field"
            
            # Simple merge: if already exists, we could check for type upgrade (e.g. int to float64)
            if camel_k not in global_structs[struct_name]:
                global_structs[struct_name][camel_k] = {
                    "type": field_type,
                    "json_tag": k
                }
            else:
                existing = global_structs[struct_name][camel_k]["type"]
                if existing == "int" and field_type == "float64":
                    global_structs[struct_name][camel_k]["type"] = "float64"
        return struct_name
    return "interface{}"

recordings_dir = r"C:\Users\Nome\Desktop\codigos\server-emu-007\recordings"
structs_dir = r"C:\Users\Nome\Desktop\codigos\server-emu-007\server\structs"
os.makedirs(structs_dir, exist_ok=True)

groups = {
    "auth": [],
    "oauth": [],
    "config": [],
    "files": [],
    "ingest": [],
    "services": []
}

# Group recordings
for fname in os.listdir(recordings_dir):
    if not fname.endswith(".json"): continue
    
    with open(os.path.join(recordings_dir, fname), "r", encoding="utf-8") as f:
        try:
            data = json.load(f)
            path = data.get("path", "")
            method = data.get("method", fname.split("_")[1] if "_" in fname else "GET")
            ret = data.get("server_return")
            
            if not ret or not isinstance(ret, dict):
                continue
                
            group = "services"
            if "authentication/api" in path: group = "auth"
            elif "oauth" in path: group = "oauth"
            elif "config/" in path: group = "config"
            elif "files/" in path: group = "files"
            elif "ingest" in path: group = "ingest"
            elif "services/" in path: group = "services"
            
            # Use the last part of path as root struct name
            parts = [p for p in path.split("/") if p]
            root_name = to_camel_case(parts[-1]) if parts else "Root"
            if group == "services" and len(parts) >= 2:
                # e.g. services/KntProfileService/GetEntitlements
                root_name = to_camel_case(parts[-2]) + to_camel_case(parts[-1])
            
            root_name += "Response"
            
            groups[group].append({
                "root": root_name,
                "data": ret
            })
        except:
            pass

# Generate structs for each group
for group_name, items in groups.items():
    if not items: continue
    
    global_structs = {}
    
    for item in items:
        # Merge into global_structs using the root_name as a starting struct
        root_name = item["root"]
        if root_name not in global_structs:
            global_structs[root_name] = {}
            
        for k, v in item["data"].items():
            field_type = infer_type(v, k, global_structs, root_name)
            camel_k = to_camel_case(k)
            if not camel_k: camel_k = "Field"
            
            if camel_k not in global_structs[root_name]:
                global_structs[root_name][camel_k] = {
                    "type": field_type,
                    "json_tag": k
                }
            else:
                existing = global_structs[root_name][camel_k]["type"]
                if existing == "int" and field_type == "float64":
                    global_structs[root_name][camel_k]["type"] = "float64"
                    
    # Write to file
    out_file = os.path.join(structs_dir, group_name + ".go")
    with open(out_file, "w", encoding="utf-8") as f:
        f.write("package structs\n\n")
        
        for s_name, fields in sorted(global_structs.items()):
            f.write(f"type {s_name} struct {{\n")
            for f_name, f_info in sorted(fields.items()):
                f_type = f_info["type"]
                json_tag = f_info["json_tag"]
                f.write(f"\t{f_name} {f_type} `json:\"{json_tag}\"`\n")
            f.write("}\n\n")
