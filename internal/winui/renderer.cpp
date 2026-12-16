#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#ifndef NOMINMAX
#define NOMINMAX
#endif
#ifndef _WIN32_WINNT
#define _WIN32_WINNT 0x0A00
#endif

#include <windows.h>
#include <windowsx.h>
#include <dwmapi.h>
#include <d2d1.h>
#include <dwrite.h>
#include <wincodec.h>
#include <math.h>
#include <string.h>
#include <stdlib.h>
#include <string>
#include <unordered_map>
#include <vector>

#include "renderer.h"

#ifndef DWMWA_USE_IMMERSIVE_DARK_MODE
#define DWMWA_USE_IMMERSIVE_DARK_MODE 20
#endif
#ifndef DWMWA_WINDOW_CORNER_PREFERENCE
#define DWMWA_WINDOW_CORNER_PREFERENCE 33
#endif

#define WM_APP_WAKE (WM_APP + 101)
#define TIMER_ANIM_ID 1

struct CachedImage {
    ID2D1Bitmap* bmp;
    UINT         w;
    UINT         h;
    uint64_t     lastUsed;
};

static HWND                    g_hwnd       = NULL;
static ID2D1Factory*           g_d2dFactory = NULL;
static ID2D1HwndRenderTarget*  g_rt         = NULL;
static ID2D1SolidColorBrush*   g_solidBrush = NULL;
static IDWriteFactory*         g_dwFactory  = NULL;
static IWICImagingFactory*     g_wicFactory = NULL;
static ID2D1Layer*             g_clipLayers[4] = {NULL, NULL, NULL, NULL};
static int                     g_clipDepth  = 0;

static std::unordered_map<uint64_t, CachedImage> g_images;
static uint64_t                g_useTick    = 1;

static ID2D1Bitmap*            g_videoBmp   = NULL;
static int                     g_videoW     = 0;
static int                     g_videoH     = 0;

static int                     g_clientW    = 1280;
static int                     g_clientH    = 780;
static float                   g_dpiScale   = 1.0f;
static bool                    g_fullscreen = false;
static WINDOWPLACEMENT         g_prevPlace  = {sizeof(WINDOWPLACEMENT)};
static bool                    g_handCursor = false;
static bool                    g_animActive = false;

static HCURSOR                 g_curArrow   = NULL;
static HCURSOR                 g_curHand    = NULL;

template <typename T>
static inline void SafeRelease(T*& p) {
    if (p) {
        p->Release();
        p = NULL;
    }
}

static std::wstring Utf8ToWide(const char* s) {
    if (!s || !*s) return L"";
    int n = MultiByteToWideChar(CP_UTF8, 0, s, -1, NULL, 0);
    if (n <= 0) return L"";
    std::wstring out(n - 1, L'\0');
    MultiByteToWideChar(CP_UTF8, 0, s, -1, &out[0], n);
    return out;
}

static char* WideToUtf8Alloc(const wchar_t* ws) {
    if (!ws) return NULL;
    int n = WideCharToMultiByte(CP_UTF8, 0, ws, -1, NULL, 0, NULL, NULL);
    if (n <= 0) return NULL;
    char* buf = (char*)malloc(n);
    if (!buf) return NULL;
    WideCharToMultiByte(CP_UTF8, 0, ws, -1, buf, n, NULL, NULL);
    return buf;
}

static bool HasRTLChars(const std::wstring& s) {
    for (wchar_t c : s) {
        if ((c >= 0x0590 && c <= 0x08FF) || (c >= 0xFB50 && c <= 0xFDFF) || (c >= 0xFE70 && c <= 0xFEFF)) {
            return true;
        }
    }
    return false;
}

static void DiscardDeviceResources() {
    for (auto& kv : g_images) {
        SafeRelease(kv.second.bmp);
    }
    g_images.clear();
    SafeRelease(g_videoBmp);
    g_videoW = 0;
    g_videoH = 0;
    for (int i = 0; i < 4; i++) {
        SafeRelease(g_clipLayers[i]);
    }
    SafeRelease(g_solidBrush);
    SafeRelease(g_rt);
}

static HRESULT EnsureDeviceResources() {
    if (g_rt) return S_OK;
    if (!g_hwnd || !g_d2dFactory) return E_FAIL;

    RECT rc;
    GetClientRect(g_hwnd, &rc);
    UINT w = (UINT)(rc.right - rc.left);
    UINT h = (UINT)(rc.bottom - rc.top);
    if (w < 1) w = 1;
    if (h < 1) h = 1;
    g_clientW = (int)w;
    g_clientH = (int)h;

    D2D1_RENDER_TARGET_PROPERTIES rtProps = D2D1::RenderTargetProperties(
        D2D1_RENDER_TARGET_TYPE_DEFAULT,
        D2D1::PixelFormat(DXGI_FORMAT_B8G8R8A8_UNORM, D2D1_ALPHA_MODE_PREMULTIPLIED),
        96.0f, 96.0f
    );
    D2D1_HWND_RENDER_TARGET_PROPERTIES hwndProps = D2D1::HwndRenderTargetProperties(
        g_hwnd,
        D2D1::SizeU(w, h),
        D2D1_PRESENT_OPTIONS_NONE
    );

    HRESULT hr = g_d2dFactory->CreateHwndRenderTarget(rtProps, hwndProps, &g_rt);
    if (FAILED(hr)) return hr;

    g_rt->SetDpi(96.0f, 96.0f);
    g_rt->SetTextAntialiasMode(D2D1_TEXT_ANTIALIAS_MODE_GRAYSCALE);

    hr = g_rt->CreateSolidColorBrush(D2D1::ColorF(1, 1, 1, 1), &g_solidBrush);
    if (FAILED(hr)) {
        DiscardDeviceResources();
        return hr;
    }

    for (int i = 0; i < 4; i++) {
        g_rt->CreateLayer(NULL, &g_clipLayers[i]);
    }
    return S_OK;
}

static void UpdateDpiScale(HWND hwnd) {
    UINT dpi = 96;
    HMODULE user32 = GetModuleHandleW(L"user32.dll");
    if (user32) {
        typedef UINT(WINAPI* GetDpiForWindowFn)(HWND);
        auto fn = (GetDpiForWindowFn)GetProcAddress(user32, "GetDpiForWindow");
        if (fn) {
            UINT d = fn(hwnd);
            if (d >= 96) dpi = d;
        }
    }
    g_dpiScale = (float)dpi / 96.0f;
}

static void PaintWindow() {
    if (FAILED(EnsureDeviceResources())) return;
    g_clipDepth = 0;
    g_rt->BeginDraw();
    goOnRender(g_clientW, g_clientH, g_dpiScale);
    while (g_clipDepth > 0) {
        g_rt->PopLayer();
        g_clipDepth--;
    }
    HRESULT hr = g_rt->EndDraw();
    if (hr == D2DERR_RECREATE_TARGET) {
        DiscardDeviceResources();
        InvalidateRect(g_hwnd, NULL, FALSE);
    }
}

static LRESULT CALLBACK WndProc(HWND hwnd, UINT msg, WPARAM wParam, LPARAM lParam) {
    switch (msg) {
    case WM_ERASEBKGND:
        return 1;

    case WM_PAINT: {
        PAINTSTRUCT ps;
        BeginPaint(hwnd, &ps);
        PaintWindow();
        EndPaint(hwnd, &ps);
        return 0;
    }

    case WM_SIZE: {
        UINT w = LOWORD(lParam);
        UINT h = HIWORD(lParam);
        if (w < 1) w = 1;
        if (h < 1) h = 1;
        g_clientW = (int)w;
        g_clientH = (int)h;
        if (g_rt) {
            HRESULT hr = g_rt->Resize(D2D1::SizeU(w, h));
            if (FAILED(hr)) {
                DiscardDeviceResources();
            }
        }
        UpdateDpiScale(hwnd);
        goOnResize((int)w, (int)h, g_dpiScale);
        InvalidateRect(hwnd, NULL, FALSE);
        return 0;
    }

    case WM_DPICHANGED: {
        UpdateDpiScale(hwnd);
        RECT* suggested = (RECT*)lParam;
        SetWindowPos(hwnd, NULL,
                     suggested->left, suggested->top,
                     suggested->right - suggested->left,
                     suggested->bottom - suggested->top,
                     SWP_NOZORDER | SWP_NOACTIVATE);
        return 0;
    }

    case WM_MOUSEMOVE: {
        float x = (float)GET_X_LPARAM(lParam);
        float y = (float)GET_Y_LPARAM(lParam);
        goOnMouseMove(x, y);
        return 0;
    }

    case WM_SETCURSOR:
        if (LOWORD(lParam) == HTCLIENT) {
            SetCursor(g_handCursor ? g_curHand : g_curArrow);
            return TRUE;
        }
        break;

    case WM_LBUTTONDOWN:
        SetCapture(hwnd);
        goOnMouseButton(0, 1, (float)GET_X_LPARAM(lParam), (float)GET_Y_LPARAM(lParam));
        return 0;
    case WM_LBUTTONUP:
        if (GetCapture() == hwnd) ReleaseCapture();
        goOnMouseButton(0, 0, (float)GET_X_LPARAM(lParam), (float)GET_Y_LPARAM(lParam));
        return 0;
    case WM_RBUTTONDOWN:
        goOnMouseButton(1, 1, (float)GET_X_LPARAM(lParam), (float)GET_Y_LPARAM(lParam));
        return 0;
    case WM_RBUTTONUP:
        goOnMouseButton(1, 0, (float)GET_X_LPARAM(lParam), (float)GET_Y_LPARAM(lParam));
        return 0;
    case WM_XBUTTONDOWN:
        if (HIWORD(wParam) == XBUTTON1) {
            goOnMouseButton(3, 1, (float)GET_X_LPARAM(lParam), (float)GET_Y_LPARAM(lParam));
            return TRUE;
        }
        break;

    case WM_MOUSEWHEEL: {
        POINT pt = {GET_X_LPARAM(lParam), GET_Y_LPARAM(lParam)};
        ScreenToClient(hwnd, &pt);
        float delta = (float)GET_WHEEL_DELTA_WPARAM(wParam) / (float)WHEEL_DELTA;
        int shift = (GetKeyState(VK_SHIFT) & 0x8000) ? 1 : 0;
        goOnMouseWheel(delta, (float)pt.x, (float)pt.y, shift);
        return 0;
    }

    case WM_KEYDOWN:
    case WM_SYSKEYDOWN: {
        int ctrl  = (GetKeyState(VK_CONTROL) & 0x8000) ? 1 : 0;
        int shift = (GetKeyState(VK_SHIFT) & 0x8000) ? 1 : 0;
        int alt   = (GetKeyState(VK_MENU) & 0x8000) ? 1 : 0;
        goOnKeyDown((int)wParam, ctrl, shift, alt);
        if (msg == WM_SYSKEYDOWN && wParam == VK_F4) break;
        return 0;
    }

    case WM_CHAR:
        if (wParam >= 0x20) {
            goOnChar((uint32_t)wParam);
        }
        return 0;

    case WM_TIMER:
        if (wParam == TIMER_ANIM_ID) {
            InvalidateRect(hwnd, NULL, FALSE);
        }
        return 0;

    case WM_APP_WAKE:
        InvalidateRect(hwnd, NULL, FALSE);
        return 0;

    case WM_CLOSE:
        goOnClose();
        DestroyWindow(hwnd);
        return 0;

    case WM_DESTROY:
        KillTimer(hwnd, TIMER_ANIM_ID);
        DiscardDeviceResources();
        PostQuitMessage(0);
        return 0;
    }
    return DefWindowProcW(hwnd, msg, wParam, lParam);
}

int wi_init_and_run(const char* title_utf8, int width, int height) {
    CoInitializeEx(NULL, COINIT_APARTMENTTHREADED);

    // Enable Per-Monitor DPI awareness if available.
    HMODULE user32 = GetModuleHandleW(L"user32.dll");
    if (user32) {
        typedef BOOL(WINAPI* SetDpiCtxFn)(HANDLE);
        auto fn = (SetDpiCtxFn)GetProcAddress(user32, "SetProcessDpiAwarenessContext");
        if (fn) {
            fn((HANDLE)(INT_PTR)-4); // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
        } else {
            SetProcessDPIAware();
        }
    }

    if (FAILED(D2D1CreateFactory(D2D1_FACTORY_TYPE_SINGLE_THREADED, &g_d2dFactory))) {
        return 1;
    }
    if (FAILED(DWriteCreateFactory(DWRITE_FACTORY_TYPE_SHARED, __uuidof(IDWriteFactory), (IUnknown**)&g_dwFactory))) {
        return 2;
    }
    if (FAILED(CoCreateInstance(CLSID_WICImagingFactory, NULL, CLSCTX_INPROC_SERVER, IID_PPV_ARGS(&g_wicFactory)))) {
        return 3;
    }

    g_curArrow = LoadCursorW(NULL, MAKEINTRESOURCEW(32512));
    g_curHand  = LoadCursorW(NULL, MAKEINTRESOURCEW(32649));

    HINSTANCE hInst = GetModuleHandleW(NULL);
    HICON hIconBig = (HICON)LoadImageW(hInst, MAKEINTRESOURCEW(1), IMAGE_ICON, 0, 0, LR_DEFAULTSIZE | LR_SHARED);
    HICON hIconSm  = (HICON)LoadImageW(hInst, MAKEINTRESOURCEW(1), IMAGE_ICON, GetSystemMetrics(SM_CXSMICON), GetSystemMetrics(SM_CYSMICON), LR_SHARED);
    if (!hIconBig) hIconBig = LoadIconW(NULL, IDI_APPLICATION);
    if (!hIconSm)  hIconSm  = hIconBig;

    WNDCLASSEXW wc = {0};
    wc.cbSize        = sizeof(wc);
    wc.style         = CS_HREDRAW | CS_VREDRAW;
    wc.lpfnWndProc   = WndProc;
    wc.hInstance     = hInst;
    wc.hIcon         = hIconBig;
    wc.hIconSm       = hIconSm;
    wc.hCursor       = g_curArrow;
    wc.hbrBackground = CreateSolidBrush(RGB(10, 11, 15));
    wc.lpszClassName = L"WatchItCinemaWnd";
    RegisterClassExW(&wc);

    std::wstring wtitle = Utf8ToWide(title_utf8);
    g_hwnd = CreateWindowExW(
        0,
        wc.lpszClassName,
        wtitle.c_str(),
        WS_OVERLAPPEDWINDOW,
        CW_USEDEFAULT, CW_USEDEFAULT,
        width, height,
        NULL, NULL, hInst, NULL
    );
    if (!g_hwnd) return 4;

    SendMessageW(g_hwnd, WM_SETICON, ICON_BIG, (LPARAM)hIconBig);
    SendMessageW(g_hwnd, WM_SETICON, ICON_SMALL, (LPARAM)hIconSm);

    BOOL dark = TRUE;
    DwmSetWindowAttribute(g_hwnd, DWMWA_USE_IMMERSIVE_DARK_MODE, &dark, sizeof(dark));
    int corner = 2; // DWMWCP_ROUND
    DwmSetWindowAttribute(g_hwnd, DWMWA_WINDOW_CORNER_PREFERENCE, &corner, sizeof(corner));

    UpdateDpiScale(g_hwnd);
    ShowWindow(g_hwnd, SW_SHOW);
    UpdateWindow(g_hwnd);

    MSG msg;
    while (GetMessageW(&msg, NULL, 0, 0) > 0) {
        TranslateMessage(&msg);
        DispatchMessageW(&msg);
    }

    SafeRelease(g_wicFactory);
    SafeRelease(g_dwFactory);
    SafeRelease(g_d2dFactory);
    CoUninitialize();
    return 0;
}

void wi_request_redraw(void) {
    if (g_hwnd) InvalidateRect(g_hwnd, NULL, FALSE);
}

void wi_post_wake(void) {
    if (g_hwnd) PostMessageW(g_hwnd, WM_APP_WAKE, 0, 0);
}

void wi_set_anim_timer(int enable) {
    if (!g_hwnd) return;
    bool want = enable != 0;
    if (want == g_animActive) return;
    g_animActive = want;
    if (want) {
        SetTimer(g_hwnd, TIMER_ANIM_ID, 16, NULL);
    } else {
        KillTimer(g_hwnd, TIMER_ANIM_ID);
    }
}

void wi_toggle_fullscreen(void) {
    if (!g_hwnd) return;
    DWORD style = (DWORD)GetWindowLongW(g_hwnd, GWL_STYLE);
    if (!g_fullscreen) {
        MONITORINFO mi = {sizeof(mi)};
        if (GetWindowPlacement(g_hwnd, &g_prevPlace) &&
            GetMonitorInfoW(MonitorFromWindow(g_hwnd, MONITOR_DEFAULTTOPRIMARY), &mi)) {
            SetWindowLongW(g_hwnd, GWL_STYLE, style & ~WS_OVERLAPPEDWINDOW);
            SetWindowPos(g_hwnd, HWND_TOP,
                         mi.rcMonitor.left, mi.rcMonitor.top,
                         mi.rcMonitor.right - mi.rcMonitor.left,
                         mi.rcMonitor.bottom - mi.rcMonitor.top,
                         SWP_NOOWNERZORDER | SWP_FRAMECHANGED);
            g_fullscreen = true;
        }
    } else {
        SetWindowLongW(g_hwnd, GWL_STYLE, style | WS_OVERLAPPEDWINDOW);
        SetWindowPlacement(g_hwnd, &g_prevPlace);
        SetWindowPos(g_hwnd, NULL, 0, 0, 0, 0,
                     SWP_NOMOVE | SWP_NOSIZE | SWP_NOZORDER | SWP_NOOWNERZORDER | SWP_FRAMECHANGED);
        g_fullscreen = false;
    }
}

int wi_is_fullscreen(void) {
    return g_fullscreen ? 1 : 0;
}

void wi_set_cursor_hand(int hand) {
    g_handCursor = hand != 0;
}

float wi_get_dpi_scale(void) {
    return g_dpiScale;
}

void wi_quit(void) {
    if (g_hwnd) PostMessageW(g_hwnd, WM_CLOSE, 0, 0);
}

char* wi_get_clipboard(void) {
    if (!OpenClipboard(g_hwnd)) return NULL;
    HANDLE h = GetClipboardData(CF_UNICODETEXT);
    char* out = NULL;
    if (h) {
        const wchar_t* ws = (const wchar_t*)GlobalLock(h);
        if (ws) {
            out = WideToUtf8Alloc(ws);
            GlobalUnlock(h);
        }
    }
    CloseClipboard();
    return out;
}

void wi_set_clipboard(const char* text_utf8) {
    std::wstring ws = Utf8ToWide(text_utf8);
    if (!OpenClipboard(g_hwnd)) return;
    EmptyClipboard();
    SIZE_T bytes = (ws.size() + 1) * sizeof(wchar_t);
    HGLOBAL hMem = GlobalAlloc(GMEM_MOVEABLE, bytes);
    if (hMem) {
        void* dst = GlobalLock(hMem);
        if (dst) {
            memcpy(dst, ws.c_str(), bytes);
            GlobalUnlock(hMem);
            SetClipboardData(CF_UNICODETEXT, hMem);
        } else {
            GlobalFree(hMem);
        }
    }
    CloseClipboard();
}

void wi_free(void* p) {
    free(p);
}

void wi_clear(float r, float g, float b, float a) {
    if (g_rt) g_rt->Clear(D2D1::ColorF(r, g, b, a));
}

void wi_fill_rect(float x, float y, float w, float h, float r, float g, float b, float a) {
    if (!g_rt || !g_solidBrush || a <= 0.001f) return;
    g_solidBrush->SetColor(D2D1::ColorF(r, g, b, a));
    g_rt->FillRectangle(D2D1::RectF(x, y, x + w, y + h), g_solidBrush);
}

void wi_fill_rounded_rect(float x, float y, float w, float h, float rx, float ry, float r, float g, float b, float a) {
    if (!g_rt || !g_solidBrush || a <= 0.001f) return;
    g_solidBrush->SetColor(D2D1::ColorF(r, g, b, a));
    D2D1_ROUNDED_RECT rr = D2D1::RoundedRect(D2D1::RectF(x, y, x + w, y + h), rx, ry);
    g_rt->FillRoundedRectangle(rr, g_solidBrush);
}

void wi_stroke_rounded_rect(float x, float y, float w, float h, float rx, float ry, float strokeW, float r, float g, float b, float a) {
    if (!g_rt || !g_solidBrush || a <= 0.001f) return;
    g_solidBrush->SetColor(D2D1::ColorF(r, g, b, a));
    D2D1_ROUNDED_RECT rr = D2D1::RoundedRect(D2D1::RectF(x, y, x + w, y + h), rx, ry);
    g_rt->DrawRoundedRectangle(rr, g_solidBrush, strokeW);
}

void wi_fill_linear_grad_rect(float x, float y, float w, float h, float rx,
                              int vertical,
                              float r0, float g0, float b0, float a0,
                              float r1, float g1, float b1, float a1) {
    if (!g_rt) return;
    D2D1_GRADIENT_STOP stops[2] = {
        {0.0f, D2D1::ColorF(r0, g0, b0, a0)},
        {1.0f, D2D1::ColorF(r1, g1, b1, a1)},
    };
    ID2D1GradientStopCollection* col = NULL;
    if (FAILED(g_rt->CreateGradientStopCollection(stops, 2, &col))) return;

    D2D1_POINT_2F p0 = D2D1::Point2F(x, y);
    D2D1_POINT_2F p1 = vertical ? D2D1::Point2F(x, y + h) : D2D1::Point2F(x + w, y);
    ID2D1LinearGradientBrush* brush = NULL;
    if (SUCCEEDED(g_rt->CreateLinearGradientBrush(D2D1::LinearGradientBrushProperties(p0, p1), col, &brush))) {
        if (rx > 0.5f) {
            g_rt->FillRoundedRectangle(D2D1::RoundedRect(D2D1::RectF(x, y, x + w, y + h), rx, rx), brush);
        } else {
            g_rt->FillRectangle(D2D1::RectF(x, y, x + w, y + h), brush);
        }
        brush->Release();
    }
    col->Release();
}

void wi_draw_radial_glow(float cx, float cy, float rx, float ry, float r, float g, float b, float innerAlpha) {
    if (!g_rt || rx <= 1.0f || ry <= 1.0f || innerAlpha <= 0.001f) return;
    D2D1_GRADIENT_STOP stops[3] = {
        {0.0f, D2D1::ColorF(r, g, b, innerAlpha)},
        {0.45f, D2D1::ColorF(r, g, b, innerAlpha * 0.36f)},
        {1.0f, D2D1::ColorF(r, g, b, 0.0f)},
    };
    ID2D1GradientStopCollection* col = NULL;
    if (FAILED(g_rt->CreateGradientStopCollection(stops, 3, &col))) return;

    ID2D1RadialGradientBrush* brush = NULL;
    D2D1_RADIAL_GRADIENT_BRUSH_PROPERTIES props = D2D1::RadialGradientBrushProperties(
        D2D1::Point2F(cx, cy), D2D1::Point2F(0, 0), rx, ry
    );
    if (SUCCEEDED(g_rt->CreateRadialGradientBrush(props, col, &brush))) {
        g_rt->FillEllipse(D2D1::Ellipse(D2D1::Point2F(cx, cy), rx, ry), brush);
        brush->Release();
    }
    col->Release();
}

void wi_draw_arc_spinner(float cx, float cy, float radius, float strokeW, float angleRad, float r, float g, float b, float a) {
    if (!g_rt || !g_solidBrush || !g_d2dFactory) return;
    float span = 2.2f;
    float a0 = angleRad;
    float a1 = angleRad + span;
    D2D1_POINT_2F p0 = D2D1::Point2F(cx + cosf(a0) * radius, cy + sinf(a0) * radius);
    D2D1_POINT_2F p1 = D2D1::Point2F(cx + cosf(a1) * radius, cy + sinf(a1) * radius);

    ID2D1PathGeometry* path = NULL;
    if (FAILED(g_d2dFactory->CreatePathGeometry(&path))) return;
    ID2D1GeometrySink* sink = NULL;
    if (SUCCEEDED(path->Open(&sink))) {
        sink->BeginFigure(p0, D2D1_FIGURE_BEGIN_HOLLOW);
        sink->AddArc(D2D1::ArcSegment(
            p1, D2D1::SizeF(radius, radius), 0.0f,
            D2D1_SWEEP_DIRECTION_CLOCKWISE, D2D1_ARC_SIZE_SMALL
        ));
        sink->EndFigure(D2D1_FIGURE_END_OPEN);
        sink->Close();
        sink->Release();

        g_solidBrush->SetColor(D2D1::ColorF(r, g, b, a));
        g_rt->DrawGeometry(path, g_solidBrush, strokeW);
    }
    path->Release();
}

void wi_push_rect_clip(float x, float y, float w, float h) {
    if (g_rt) {
        g_rt->PushAxisAlignedClip(D2D1::RectF(x, y, x + w, y + h), D2D1_ANTIALIAS_MODE_PER_PRIMITIVE);
    }
}

void wi_pop_rect_clip(void) {
    if (g_rt) {
        g_rt->PopAxisAlignedClip();
    }
}

void wi_push_rounded_clip(float x, float y, float w, float h, float radius) {
    if (!g_rt || !g_d2dFactory || g_clipDepth >= 4 || !g_clipLayers[g_clipDepth]) return;
    ID2D1RoundedRectangleGeometry* geom = NULL;
    if (FAILED(g_d2dFactory->CreateRoundedRectangleGeometry(
            D2D1::RoundedRect(D2D1::RectF(x, y, x + w, y + h), radius, radius), &geom))) {
        return;
    }
    D2D1_LAYER_PARAMETERS lp = D2D1::LayerParameters(
        D2D1::RectF(x, y, x + w, y + h),
        geom,
        D2D1_ANTIALIAS_MODE_PER_PRIMITIVE,
        D2D1::IdentityMatrix(),
        1.0f,
        NULL,
        D2D1_LAYER_OPTIONS_NONE
    );
    g_rt->PushLayer(lp, g_clipLayers[g_clipDepth]);
    g_clipDepth++;
    geom->Release();
}

void wi_pop_rounded_clip(void) {
    if (g_rt && g_clipDepth > 0) {
        g_rt->PopLayer();
        g_clipDepth--;
    }
}

static IDWriteTextLayout* BuildTextLayout(const std::wstring& ws, float maxW, float maxH,
                                          float fontSize, int weight, int align, int wrap, int autoRTL) {
    if (!g_dwFactory) return NULL;
    DWRITE_FONT_WEIGHT fw = DWRITE_FONT_WEIGHT_NORMAL;
    if (weight >= 700) fw = DWRITE_FONT_WEIGHT_BOLD;
    else if (weight >= 600) fw = DWRITE_FONT_WEIGHT_SEMI_BOLD;
    else if (weight >= 500) fw = DWRITE_FONT_WEIGHT_MEDIUM;

    IDWriteTextFormat* fmt = NULL;
    if (FAILED(g_dwFactory->CreateTextFormat(
            L"Segoe UI", NULL, fw, DWRITE_FONT_STYLE_NORMAL, DWRITE_FONT_STRETCH_NORMAL,
            fontSize, L"en-US", &fmt))) {
        return NULL;
    }

    if (autoRTL && HasRTLChars(ws)) {
        fmt->SetReadingDirection(DWRITE_READING_DIRECTION_RIGHT_TO_LEFT);
        if (align == 0) fmt->SetTextAlignment(DWRITE_TEXT_ALIGNMENT_LEADING);
        else if (align == 1) fmt->SetTextAlignment(DWRITE_TEXT_ALIGNMENT_CENTER);
        else fmt->SetTextAlignment(DWRITE_TEXT_ALIGNMENT_TRAILING);
    } else {
        fmt->SetReadingDirection(DWRITE_READING_DIRECTION_LEFT_TO_RIGHT);
        if (align == 0) fmt->SetTextAlignment(DWRITE_TEXT_ALIGNMENT_LEADING);
        else if (align == 1) fmt->SetTextAlignment(DWRITE_TEXT_ALIGNMENT_CENTER);
        else fmt->SetTextAlignment(DWRITE_TEXT_ALIGNMENT_TRAILING);
    }

    fmt->SetWordWrapping(wrap ? DWRITE_WORD_WRAPPING_WRAP : DWRITE_WORD_WRAPPING_NO_WRAP);

    if (!wrap) {
        DWRITE_TRIMMING trim = {DWRITE_TRIMMING_GRANULARITY_CHARACTER, 0, 0};
        IDWriteInlineObject* ellip = NULL;
        if (SUCCEEDED(g_dwFactory->CreateEllipsisTrimmingSign(fmt, &ellip))) {
            fmt->SetTrimming(&trim, ellip);
            ellip->Release();
        }
    }

    IDWriteTextLayout* layout = NULL;
    g_dwFactory->CreateTextLayout(ws.c_str(), (UINT32)ws.size(), fmt,
                                  maxW > 1.0f ? maxW : 1.0f,
                                  maxH > 1.0f ? maxH : 1.0f,
                                  &layout);
    fmt->Release();
    return layout;
}

void wi_draw_text(const char* text_utf8, float x, float y, float w, float h,
                  float fontSize, int weight,
                  float r, float g, float b, float a,
                  int align, int wrap, int autoRTL) {
    if (!g_rt || !g_solidBrush || !text_utf8 || !*text_utf8 || a <= 0.001f) return;
    std::wstring ws = Utf8ToWide(text_utf8);
    if (ws.empty()) return;
    IDWriteTextLayout* layout = BuildTextLayout(ws, w, h, fontSize, weight, align, wrap, autoRTL);
    if (!layout) return;
    g_solidBrush->SetColor(D2D1::ColorF(r, g, b, a));
    g_rt->DrawTextLayout(D2D1::Point2F(x, y), layout, g_solidBrush, D2D1_DRAW_TEXT_OPTIONS_ENABLE_COLOR_FONT);
    layout->Release();
}

float wi_measure_text_height(const char* text_utf8, float maxW, float fontSize, int weight, int autoRTL) {
    if (!text_utf8 || !*text_utf8) return 0.0f;
    std::wstring ws = Utf8ToWide(text_utf8);
    if (ws.empty()) return 0.0f;
    IDWriteTextLayout* layout = BuildTextLayout(ws, maxW, 10000.0f, fontSize, weight, 0, 1, autoRTL);
    if (!layout) return fontSize * 1.4f;
    DWRITE_TEXT_METRICS m;
    float res = fontSize * 1.4f;
    if (SUCCEEDED(layout->GetMetrics(&m))) {
        res = m.height;
    }
    layout->Release();
    return res;
}

float wi_measure_text_width(const char* text_utf8, float fontSize, int weight) {
    if (!text_utf8 || !*text_utf8) return 0.0f;
    std::wstring ws = Utf8ToWide(text_utf8);
    if (ws.empty()) return 0.0f;
    IDWriteTextLayout* layout = BuildTextLayout(ws, 10000.0f, 1000.0f, fontSize, weight, 0, 0, 0);
    if (!layout) return 0.0f;
    DWRITE_TEXT_METRICS m;
    float res = 0.0f;
    if (SUCCEEDED(layout->GetMetrics(&m))) {
        res = m.widthIncludingTrailingWhitespace;
    }
    layout->Release();
    return res;
}

int wi_has_image(uint64_t id) {
    auto it = g_images.find(id);
    if (it != g_images.end() && it->second.bmp != NULL) {
        it->second.lastUsed = ++g_useTick;
        return 1;
    }
    return 0;
}

int wi_upload_image(uint64_t id, const void* bytes, int len) {
    if (!g_rt || !g_wicFactory || !bytes || len <= 0) return 0;
    if (wi_has_image(id)) return 1;

    IWICStream* stream = NULL;
    if (FAILED(g_wicFactory->CreateStream(&stream))) return 0;
    if (FAILED(stream->InitializeFromMemory((BYTE*)bytes, (DWORD)len))) {
        stream->Release();
        return 0;
    }

    IWICBitmapDecoder* decoder = NULL;
    if (FAILED(g_wicFactory->CreateDecoderFromStream(stream, NULL, WICDecodeMetadataCacheOnDemand, &decoder))) {
        stream->Release();
        return 0;
    }

    IWICBitmapFrameDecode* frame = NULL;
    if (FAILED(decoder->GetFrame(0, &frame))) {
        decoder->Release();
        stream->Release();
        return 0;
    }

    IWICFormatConverter* conv = NULL;
    if (FAILED(g_wicFactory->CreateFormatConverter(&conv))) {
        frame->Release();
        decoder->Release();
        stream->Release();
        return 0;
    }

    HRESULT hr = conv->Initialize(frame, GUID_WICPixelFormat32bppPBGRA,
                                  WICBitmapDitherTypeNone, NULL, 0.0f, WICBitmapPaletteTypeMedianCut);
    ID2D1Bitmap* bmp = NULL;
    UINT w = 0, h = 0;
    if (SUCCEEDED(hr)) {
        conv->GetSize(&w, &h);
        hr = g_rt->CreateBitmapFromWicBitmap(conv, NULL, &bmp);
    }

    conv->Release();
    frame->Release();
    decoder->Release();
    stream->Release();

    if (FAILED(hr) || !bmp) return 0;

    g_images[id] = CachedImage{bmp, w, h, ++g_useTick};
    return 1;
}

void wi_draw_image(uint64_t id, float x, float y, float w, float h, float radius, int coverMode, float opacity) {
    if (!g_rt || opacity <= 0.001f) return;
    auto it = g_images.find(id);
    if (it == g_images.end() || !it->second.bmp) return;
    it->second.lastUsed = ++g_useTick;

    ID2D1Bitmap* bmp = it->second.bmp;
    float bw = (float)it->second.w;
    float bh = (float)it->second.h;
    if (bw <= 0 || bh <= 0 || w <= 0 || h <= 0) return;

    D2D1_RECT_F src = D2D1::RectF(0, 0, bw, bh);
    D2D1_RECT_F dst = D2D1::RectF(x, y, x + w, y + h);

    if (coverMode) {
        float targetAspect = w / h;
        float imgAspect = bw / bh;
        if (imgAspect > targetAspect) {
            float cropW = bh * targetAspect;
            float dx = (bw - cropW) * 0.5f;
            src = D2D1::RectF(dx, 0, dx + cropW, bh);
        } else {
            float cropH = bw / targetAspect;
            float dy = (bh - cropH) * 0.5f;
            src = D2D1::RectF(0, dy, bw, dy + cropH);
        }
    }

    if (radius > 0.5f) {
        wi_push_rounded_clip(x, y, w, h, radius);
        g_rt->DrawBitmap(bmp, dst, opacity, D2D1_BITMAP_INTERPOLATION_MODE_LINEAR, src);
        wi_pop_rounded_clip();
    } else {
        g_rt->DrawBitmap(bmp, dst, opacity, D2D1_BITMAP_INTERPOLATION_MODE_LINEAR, src);
    }
}

void wi_evict_images(int maxCount) {
    if ((int)g_images.size() <= maxCount) return;
    while ((int)g_images.size() > maxCount) {
        auto oldest = g_images.begin();
        for (auto it = g_images.begin(); it != g_images.end(); ++it) {
            if (it->second.lastUsed < oldest->second.lastUsed) {
                oldest = it;
            }
        }
        SafeRelease(oldest->second.bmp);
        g_images.erase(oldest);
    }
}

void wi_update_video_frame(const void* bgra, int w, int h) {
    if (!g_rt || !bgra || w <= 0 || h <= 0) return;
    if (!g_videoBmp || g_videoW != w || g_videoH != h) {
        SafeRelease(g_videoBmp);
        D2D1_BITMAP_PROPERTIES props = D2D1::BitmapProperties(
            D2D1::PixelFormat(DXGI_FORMAT_B8G8R8A8_UNORM, D2D1_ALPHA_MODE_IGNORE)
        );
        if (FAILED(g_rt->CreateBitmap(D2D1::SizeU((UINT32)w, (UINT32)h), props, &g_videoBmp))) {
            g_videoW = 0;
            g_videoH = 0;
            return;
        }
        g_videoW = w;
        g_videoH = h;
    }
    D2D1_RECT_U dstRect = D2D1::RectU(0, 0, (UINT32)w, (UINT32)h);
    g_videoBmp->CopyFromMemory(&dstRect, bgra, (UINT32)(w * 4));
}

void wi_draw_video_frame(float x, float y, float w, float h) {
    if (!g_rt || !g_videoBmp || g_videoW <= 0 || g_videoH <= 0 || w <= 0 || h <= 0) return;
    float targetAspect = w / h;
    float vidAspect = (float)g_videoW / (float)g_videoH;
    float dw = w, dh = h, dx = x, dy = y;
    if (vidAspect > targetAspect) {
        dh = w / vidAspect;
        dy = y + (h - dh) * 0.5f;
    } else {
        dw = h * vidAspect;
        dx = x + (w - dw) * 0.5f;
    }
    D2D1_RECT_F dst = D2D1::RectF(dx, dy, dx + dw, dy + dh);
    g_rt->DrawBitmap(g_videoBmp, dst, 1.0f, D2D1_BITMAP_INTERPOLATION_MODE_LINEAR);
}
