// glue.c: the functions image's lcms package calls in lcms2.wasm, over Little CMS 2.20 (lcms2.h).
#include <stdlib.h>
#include <string.h>
#include "lcms2.h"

__attribute__((export_name("lc_alloc"))) void *lc_alloc(size_t n) { return malloc(n); }
__attribute__((export_name("lc_free"))) void lc_free(void *p) { free(p); }

static void quiet(cmsContext c, cmsUInt32Number code, const char *text) { (void)c; (void)code; (void)text; }

// Built-in profiles: 0 sRGB (IEC 61966-2-1), 1 Display P3 (P3 primaries of SMPTE EG 432-1, D65, the sRGB curve),
// 2 Adobe RGB (1998) (Adobe RGB (1998) Color Image Encoding 2005-05, gamma 563/256), 3 gray (D50, the sRGB curve).
static cmsHPROFILE builtin(int kind) {
	cmsCIExyY d65 = {0.3127, 0.3290, 1.0};
	double srgb[5] = {2.4, 1.0 / 1.055, 0.055 / 1.055, 1.0 / 12.92, 0.04045};
	switch (kind) {
	case 0:
		return cmsCreate_sRGBProfile();
	case 1: {
		cmsCIExyYTRIPLE p3 = {{0.680, 0.320, 1.0}, {0.265, 0.690, 1.0}, {0.150, 0.060, 1.0}};
		cmsToneCurve *c = cmsBuildParametricToneCurve(NULL, 4, srgb);
		cmsToneCurve *t[3] = {c, c, c};
		cmsHPROFILE h = cmsCreateRGBProfile(&d65, &p3, t);
		cmsFreeToneCurve(c);
		if (h) {
			cmsMLU *m = cmsMLUalloc(NULL, 1);
			cmsMLUsetASCII(m, "en", "US", "Display P3");
			cmsWriteTag(h, cmsSigProfileDescriptionTag, m);
			cmsMLUfree(m);
		}
		return h;
	}
	case 2: {
		cmsCIExyYTRIPLE a = {{0.6400, 0.3300, 1.0}, {0.2100, 0.7100, 1.0}, {0.1500, 0.0600, 1.0}};
		cmsToneCurve *c = cmsBuildGamma(NULL, 563.0 / 256.0);
		cmsToneCurve *t[3] = {c, c, c};
		cmsHPROFILE h = cmsCreateRGBProfile(&d65, &a, t);
		cmsFreeToneCurve(c);
		if (h) {
			cmsMLU *m = cmsMLUalloc(NULL, 1);
			cmsMLUsetASCII(m, "en", "US", "Adobe RGB (1998) compatible");
			cmsWriteTag(h, cmsSigProfileDescriptionTag, m);
			cmsMLUfree(m);
		}
		return h;
	}
	case 3: {
		cmsToneCurve *c = cmsBuildParametricToneCurve(NULL, 4, srgb);
		cmsHPROFILE h = cmsCreateGrayProfile(cmsD50_xyY(), c);
		cmsFreeToneCurve(c);
		if (h) {
			cmsMLU *m = cmsMLUalloc(NULL, 1);
			cmsMLUsetASCII(m, "en", "US", "Gray D50 sRGB curve");
			cmsWriteTag(h, cmsSigProfileDescriptionTag, m);
			cmsMLUfree(m);
		}
		return h;
	}
	}
	return NULL;
}

// lc_builtin writes built-in profile kind to out (capacity cap) and returns its size, or the negated size needed
// when cap is too small, or 0 on failure.
__attribute__((export_name("lc_builtin"))) int lc_builtin(int kind, unsigned char *out, int cap) {
	cmsSetLogErrorHandler(quiet);
	cmsHPROFILE h = builtin(kind);
	if (!h) return 0;
	cmsUInt32Number n = 0;
	if (!cmsSaveProfileToMem(h, NULL, &n)) { cmsCloseProfile(h); return 0; }
	if ((int)n > cap) { cmsCloseProfile(h); return -(int)n; }
	cmsBool ok = cmsSaveProfileToMem(h, out, &n);
	cmsCloseProfile(h);
	return ok ? (int)n : 0;
}

// lc_space gives the data colour space signature of a profile, 0 when it cannot be read.
__attribute__((export_name("lc_space"))) unsigned lc_space(const unsigned char *p, int n) {
	cmsSetLogErrorHandler(quiet);
	cmsHPROFILE h = cmsOpenProfileFromMem(p, n);
	if (!h) return 0;
	unsigned s = cmsGetColorSpace(h);
	cmsCloseProfile(h);
	return s;
}

// Pixel layouts the Go side passes.
enum { RGBA8 = 0, CMYK8 = 1, GRAYA8 = 2 };

static cmsUInt32Number layout(int l) {
	switch (l) {
	case RGBA8: return TYPE_RGBA_8;
	case CMYK8: return TYPE_CMYK_8;
	case GRAYA8: return TYPE_GRAYA_8;
	}
	return 0;
}

// lc_transform converts n pixels from in (layout inl, profile src) to out (layout outl, profile dst) with an ICC
// rendering intent and lcms2 flags. Returns 0, or 1 when src cannot be read, 2 when dst cannot be read, 3 when
// lcms2 cannot build the transform.
__attribute__((export_name("lc_transform"))) int lc_transform(const unsigned char *src, int srcn,
		const unsigned char *dst, int dstn, int inl, int outl, int intent, unsigned flags,
		const void *in, void *out, int n) {
	cmsSetLogErrorHandler(quiet);
	cmsHPROFILE s = cmsOpenProfileFromMem(src, srcn);
	if (!s) return 1;
	cmsHPROFILE d = cmsOpenProfileFromMem(dst, dstn);
	if (!d) { cmsCloseProfile(s); return 2; }
	cmsHTRANSFORM t = cmsCreateTransform(s, layout(inl), d, layout(outl), intent, flags);
	cmsCloseProfile(s);
	cmsCloseProfile(d);
	if (!t) return 3;
	cmsDoTransform(t, in, out, n);
	cmsDeleteTransform(t);
	return 0;
}
