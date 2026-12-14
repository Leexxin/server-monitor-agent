using System;
using System.IO;
using System.Security.Principal;
using System.Windows.Forms;
using System.Threading;

[assembly:System.Reflection.AssemblyTitle("SMA 管理中心")]
[assembly:System.Reflection.AssemblyProduct("SMA")]
[assembly:System.Reflection.AssemblyVersion("0.3.3.0")]
[assembly:System.Reflection.AssemblyFileVersion("0.3.3.0")]

namespace SmaManager {
    internal static class Program {
        [STAThread] static void Main(string[] args){
            Environment.CurrentDirectory=Path.GetTempPath();
            Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
            if(!new WindowsPrincipal(WindowsIdentity.GetCurrent()).IsInRole(WindowsBuiltInRole.Administrator)){
                MessageBox.Show("请以管理员身份打开 SMA 管理中心，以便读取凭据和管理服务。","SMA",MessageBoxButtons.OK,MessageBoxIcon.Information);Environment.ExitCode=1;return;
            }
            try{
                if(args.Length==4&&args[0]=="--maintenance"){Application.Run(Maintenance.Window(args[1],args[2],int.Parse(args[3])));return;}
                if(args.Length==2&&args[0]=="--self-test"){
                    var test=new ManagerForm();test.TestDirectory=Path.GetFullPath(args[1]);Application.Run(test);return;
                }
                string name="Local\\SMA.Manager."+WindowsIdentity.GetCurrent().User.Value;
                bool first;
                using(var instance=new Mutex(false,name,out first))
                using(var wake=new EventWaitHandle(false,EventResetMode.AutoReset,name+".Show")){
                    if(!first){wake.Set();return;}
                    var form=new ManagerForm();RegisteredWaitHandle watcher=null;
                    form.Shown+=delegate{
                        watcher=ThreadPool.RegisterWaitForSingleObject(wake,delegate(object state,bool timedOut){
                            try{if(!form.IsDisposed&&form.IsHandleCreated)form.BeginInvoke((MethodInvoker)form.RestoreFromTray);}catch(InvalidOperationException){}
                        },null,Timeout.Infinite,false);
                    };
                    try{Application.Run(form);}finally{if(watcher!=null)watcher.Unregister(null);}
                }
            }catch(Exception e){
                if(args.Length==2&&args[0]=="--self-test"){Directory.CreateDirectory(args[1]);File.WriteAllText(Path.Combine(args[1],"gui-fatal.txt"),AgentClient.Redact(e.ToString()));Environment.ExitCode=1;return;}
                MessageBox.Show(AgentClient.Redact(e.Message),"SMA 管理中心未能启动",MessageBoxButtons.OK,MessageBoxIcon.Error);Environment.ExitCode=1;
            }
        }
    }
}
