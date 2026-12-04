// Direct CV: patching instructions for metaMPC on the MPC, with no MetaModule counterpart.
//
// A cable into In N tells metaMPC (src/engine.cc, find_direct_cv) to send that cable's source to the MPC's CV Out N
// when CV OUT is DIRECT, through CV Out N's map. The module itself does nothing to the signal. Its slug
// "metaMPC:DirectCV" is saved in patches and must never change; neither may the order of the inputs.
// The lights show each input: green for positive volts, red for negative, full at 10 V.
#include "plugin.hpp"

namespace
{

constexpr int Jacks = 8;

struct DirectCV : Module {
	enum ParamId { PARAMS_LEN };
	enum InputId { ENUMS(CV_INPUT, Jacks), INPUTS_LEN };
	enum OutputId { OUTPUTS_LEN };
	enum LightId { ENUMS(CV_LIGHT, Jacks * 2), LIGHTS_LEN }; // green, red per jack

	dsp::ClockDivider lightDivider;

	DirectCV() {
		config(PARAMS_LEN, INPUTS_LEN, OUTPUTS_LEN, LIGHTS_LEN);
		for (int i = 0; i < Jacks; i++)
			configInput(CV_INPUT + i, string::f("CV Out %d", i + 1));
		lightDivider.setDivision(64);
	}

	void process(const ProcessArgs &args) override {
		if (!lightDivider.process())
			return;
		const float dt = args.sampleTime * lightDivider.getDivision();
		for (int i = 0; i < Jacks; i++) {
			const float v = inputs[CV_INPUT + i].getVoltage();
			lights[CV_LIGHT + 2 * i].setBrightnessSmooth(std::fmax(v / 10.f, 0.f), dt);
			lights[CV_LIGHT + 2 * i + 1].setBrightnessSmooth(std::fmax(-v / 10.f, 0.f), dt);
		}
	}
};

// panel layout, in mm (4 HP = 20.32 mm wide, 128.5 mm high)
constexpr float RowTop = 20.f, RowStep = 13.f;
constexpr float NumberX = 3.6f, JackX = 10.6f, LightX = 17.4f;
constexpr float TitleY = 8.5f, FooterY = 122.5f;

// The panel text. VCV does not draw SVG text, so it is drawn here with Rack's own DejaVu Sans.
struct PanelText : TransparentWidget {
	void draw(const DrawArgs &args) override {
		std::shared_ptr<window::Font> font = APP->window->loadFont(asset::system("res/fonts/DejaVuSans.ttf"));
		if (!font)
			return;
		nvgFontFaceId(args.vg, font->handle);
		nvgFillColor(args.vg, nvgRGB(0xff, 0xff, 0xff));
		nvgTextAlign(args.vg, NVG_ALIGN_CENTER | NVG_ALIGN_MIDDLE);
		nvgFontSize(args.vg, 9.f);
		nvgText(args.vg, mm2px(10.16f), mm2px(TitleY), "DIRECT CV", nullptr);
		nvgFontSize(args.vg, 10.f);
		for (int i = 0; i < Jacks; i++) {
			const std::string n = std::to_string(i + 1);
			nvgText(args.vg, mm2px(NumberX), mm2px(RowTop + i * RowStep), n.c_str(), nullptr);
		}
		nvgFontSize(args.vg, 8.f);
		nvgText(args.vg, mm2px(10.16f), mm2px(FooterY), "metaMPC", nullptr);
	}
};

struct DirectCVWidget : ModuleWidget {
	DirectCVWidget(DirectCV *module) {
		setModule(module);
		setPanel(createPanel(asset::plugin(pluginInstance, "res/DirectCV.svg")));
		auto *text = new PanelText;
		text->box.size = box.size;
		addChild(text);
		for (int i = 0; i < Jacks; i++) {
			const float y = RowTop + i * RowStep;
			addInput(createInputCentered<PJ301MPort>(mm2px(Vec(JackX, y)), module, DirectCV::CV_INPUT + i));
			addChild(createLightCentered<SmallLight<GreenRedLight>>(mm2px(Vec(LightX, y)), module,
																	 DirectCV::CV_LIGHT + 2 * i));
		}
	}
};

} // namespace

Model *modelDirectCV = createModel<DirectCV, DirectCVWidget>("DirectCV");
