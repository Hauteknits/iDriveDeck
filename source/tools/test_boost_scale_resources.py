"""Native rail-range controls preserve the upstream dashboard and N57 selectors."""
import importlib.util
from io import BytesIO
from pathlib import Path
import sys
import tempfile
import unittest
from xml.etree import ElementTree as ET
from zipfile import ZipFile

ROOT = Path(__file__).resolve().parents[1]
XML = ROOT / "native/manifests/BoostDeck.xml"
sys.path.insert(0, str(ROOT / "tools"))
PACKAGED_ACCENT_MODEL = "65300"  # native/src/common/deck_accent.h
DIAL_FRAMES = (57001, 57300)


class BoostScaleResources(unittest.TestCase):
    def setUp(self):
        self.current = ET.parse(XML)

    def test_generator_reproduces_committed_layout(self):
        spec = importlib.util.spec_from_file_location("boost_generator", ROOT / "tools/make_boostdeck_extended.py")
        generator = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(generator)
        with tempfile.TemporaryDirectory() as directory:
            generated = Path(directory) / "BoostDeck.xml"
            generated.write_bytes(XML.read_bytes())
            generator.XML = generated
            generator.update_xml()
            self.assertEqual(generated.read_bytes(), XML.read_bytes())
        self.assertEqual(generator.SETTINGS[8], ("Diesel rail display scale", 4))

    def test_empty_settings_status_starts_hidden(self):
        label = self.current.find(".//hmiState[@id='520']/components/label[@id='118']")
        self.assertEqual(label.find("properties/property[@id='3']").get("value"), "false")

    def test_preserves_dashboard_geometry_and_existing_images(self):
        with ZipFile(ROOT.parent / "packages/dashboard.zip") as package:
            original = ET.fromstring(package.read("BoostDeck/BoostDeck.xml"))
        for component in original.findall(".//hmiState[@id='100']/components/*"):
            if component.get("model") == PACKAGED_ACCENT_MODEL:
                continue  # added by tools/paint_app_accents.py when packaging
            if component.get("id") == "318":
                component.find("properties/property[@id='10']").set("value", "36")
            updated = self.current.find(f".//hmiState[@id='100']/components/*[@id='{component.get('id')}']")
            self.assertIsNotNone(updated)
            self.assertEqual(ET.tostring(component).strip(), ET.tostring(updated).strip())
        unit = self.current.find(".//hmiState[@id='100']/components/label[@id='319']")
        self.assertIsNotNone(unit)
        self.assertEqual(unit.get("model"), "380")
        self.assertEqual({p.get("id"): p.get("value") for p in unit.findall("properties/property")},
                         {"20": "1080", "21": "373", "9": "112", "10": "40"})
        self.assertIsNotNone(self.current.find(".//models/raDataModel[@id='380'][@modelType='Richtext']"))
        for model in original.findall(".//models/imageIdModel"):
            if model.get("id") in (PACKAGED_ACCENT_MODEL, "64801"):  # accent bar, staged menu preview
                continue
            self.assertEqual(model.attrib, self.current.find(f".//models/imageIdModel[@id='{model.get('id')}']").attrib)

    def test_radio_callbacks_models_and_return_destination(self):
        self.assertEqual(self.current.find(".//hmiAction[@id='529']").get("target"), "529")
        self.assertEqual(self.current.find(".//hmiState[@id='520']/components/button[@model='128']").get("action"), "529")
        for choice in range(4):
            radio = self.current.find(f".//hmiState[@id='529']/components/radiobutton[@id='{860+choice}']")
            self.assertEqual(radio.get("model"), str(5160+choice))
            self.assertEqual(radio.get("textModel"), str(860+choice))
            self.assertEqual(radio.get("action"), str(2160+choice))
            action = self.current.find(f".//combinedAction[@id='{2160+choice}']/actions")
            self.assertEqual(action.find("raAction").get("id"), str(2560+choice))
            self.assertEqual(action.find("hmiAction").get("target"), "520")

    def test_connector_namespaces_and_n57_profile_controls(self):
        manifest = ET.parse(ROOT / "native/manifests/BoostDeck.manifest")
        self.assertEqual(manifest.findtext(".//pluginAppConnector/id"), "100")
        for selector in (".//models/*", ".//pluginApp/actions/*", ".//hmiState"):
            ids = [node.get("id") for node in self.current.findall(selector)]
            self.assertEqual(len(ids), len(set(ids)))
        models = {node.get("id") for node in self.current.findall(".//models/*")}
        for node in self.current.findall(".//hmiState/*/*"):
            for attribute in ("model", "textModel"):
                if attribute in node.attrib:
                    self.assertIn(node.get(attribute), models)
        profile = self.current.findall(".//hmiState[@id='501']/components/radiobutton")
        self.assertEqual([p.get("text") for p in profile], ["Gasoline", "Diesel / pinned N57",
                         "Hide emissions gauges", "Show emissions gauges"])

    def test_active_gauges_page_toggles_each_slot_in_place(self):
        # IDs match boost_deck.cpp kSlotToggleFirst, kSlotCheckedFirst and kEnableAllGauges.
        entry = self.current.find(".//hmiState[@id='520']/components/button[@action='530']")
        self.assertEqual(entry.get("text"), "Active gauges")
        self.assertEqual(self.current.find(".//pluginApp/actions/hmiAction[@id='530']").get("target"), "530")
        page = self.current.find(".//hmiState[@id='530']")
        self.assertEqual(page.get("parentId"), "520")
        components = list(page.find("components"))
        self.assertEqual([(c.tag, c.get("action")) for c in components],
                         [("button", "5770")] + [("checkbox", str(5760 + i)) for i in range(9)])
        self.assertEqual(components[0].get("text"), "Enable all gauges")
        # Wired like CarPlayDeck's checkboxes: raBoolModel tick plus a text model for the label.
        for slot, node in enumerate(components[1:]):
            self.assertEqual(node.get("model"), str(5780 + slot))
            self.assertEqual(node.get("textModel"), str(5760 + slot))
            self.assertIsNotNone(self.current.find(f".//models/raBoolModel[@id='{5780 + slot}']"))
            self.assertIsNotNone(self.current.find(f".//models/raDataModel[@id='{5760 + slot}'][@modelType='Richtext']"))
        # Plain callbacks: a toggle stays on the page instead of returning to settings.
        for action in ["5770"] + [str(5760 + i) for i in range(9)]:
            self.assertIsNotNone(self.current.find(f".//pluginApp/actions/raAction[@id='{action}']"))

    def test_regenerated_images_preserve_all_packaged_pixels(self):
        from make_boostdeck_extended import update_images
        from PIL import Image
        with ZipFile(ROOT.parent / "packages/dashboard.zip") as package, tempfile.TemporaryDirectory() as directory:
            original_bytes = package.read("BoostDeck/BoostDeck_ALL_Images.zip")
            source, generated = Path(directory)/"original.zip", Path(directory)/"generated.zip"
            source.write_bytes(original_bytes)
            update_images(source, generated)
            with ZipFile(BytesIO(original_bytes)) as original, ZipFile(generated) as updated:
                # Packaging adds the menu preview and accent bars, which the source build does not make.
                packaged_only = {name for name in original.namelist()
                                 if name == "64802.png" or 65200 <= int(name[:-4]) < 65300}
                self.assertEqual(set(original.namelist()) - set(updated.namelist()), packaged_only)
                for name in sorted(set(original.namelist()) - packaged_only):
                    a = Image.open(BytesIO(original.read(name))).convert("RGBA")
                    b = Image.open(BytesIO(updated.read(name))).convert("RGBA")
                    self.assertEqual(a.size, b.size, name)
                    # Dial frames are colour-quantized; the result depends on the Pillow version.
                    if not DIAL_FRAMES[0] <= int(name[:-4]) < DIAL_FRAMES[1]:
                        self.assertEqual(a.tobytes(), b.tobytes(), name)


if __name__ == "__main__":
    unittest.main()
