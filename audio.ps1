$ErrorActionPreference = 'Stop'
$cs = @"
using System;
using System.Text;
using System.Runtime.InteropServices;
[StructLayout(LayoutKind.Sequential)] public struct KqPropKey { public Guid fmtid; public int pid; }
[StructLayout(LayoutKind.Explicit, Size = 24)] public struct KqPropVariant { [FieldOffset(0)] public ushort vt; [FieldOffset(8)] public IntPtr p; }
[ComImport, Guid("886d8eeb-8cf2-4446-8d02-cdba1dbdcf99"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
public interface IKqPropertyStore { [PreserveSig] int GetCount(out int c); [PreserveSig] int GetAt(int i, out KqPropKey k); [PreserveSig] int GetValue(ref KqPropKey k, out KqPropVariant v); }
[ComImport, Guid("D666063F-1587-4E43-81F1-B948E807363F"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
public interface IKqDevice { [PreserveSig] int Activate(ref Guid iid, int ctx, IntPtr p, out IntPtr o); [PreserveSig] int OpenPropertyStore(int access, out IKqPropertyStore s); [PreserveSig] int GetId([MarshalAs(UnmanagedType.LPWStr)] out string id); }
[ComImport, Guid("A95664D2-9614-4F35-A746-DE8DB63617E6"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
public interface IKqEnumerator { [PreserveSig] int EnumAudioEndpoints(int flow, int mask, out IntPtr c); [PreserveSig] int GetDefaultAudioEndpoint(int flow, int role, out IKqDevice d); }
[ComImport, Guid("BCDE0395-E52F-467C-8E3D-C4579291692E")] public class KqEnumeratorCom {}
public static class KoteqAudio {
  [DllImport("ole32.dll")] static extern int PropVariantClear(ref KqPropVariant v);
  static string B(string s) { return Convert.ToBase64String(Encoding.UTF8.GetBytes(s == null ? "" : s)); }
  public static string Default() {
    IKqEnumerator e = (IKqEnumerator)new KqEnumeratorCom();
    IKqDevice d;
    if (e.GetDefaultAudioEndpoint(0, 0, out d) != 0 || d == null) { Marshal.ReleaseComObject(e); return "NONE"; }
    string id;
    d.GetId(out id);
    string name = "";
    IKqPropertyStore s;
    if (d.OpenPropertyStore(0, out s) == 0 && s != null) {
      KqPropKey k = new KqPropKey();
      k.fmtid = new Guid("a45c254e-df1c-4efd-8020-67d146a850e0");
      k.pid = 14;
      KqPropVariant v;
      if (s.GetValue(ref k, out v) == 0) { if (v.vt == 31) { name = Marshal.PtrToStringUni(v.p); } PropVariantClear(ref v); }
      Marshal.ReleaseComObject(s);
    }
    Marshal.ReleaseComObject(d);
    Marshal.ReleaseComObject(e);
    return B(id) + "|" + B(name);
  }
}
"@
Add-Type -TypeDefinition $cs -Language CSharp
$parent = [int]'__PPID__'
$last = ''
while ($true) {
  if ($parent -gt 0 -and -not (Get-Process -Id $parent -ErrorAction SilentlyContinue)) { break }
  try { $cur = [KoteqAudio]::Default() } catch { $cur = 'ERR' }
  if ($cur -ne $last) { [Console]::Out.WriteLine($cur); [Console]::Out.Flush(); $last = $cur }
  Start-Sleep -Milliseconds 1500
}
