import io.nekohasekai.sagernet.fmt.tsubasa.TsubasaProfile;
import java.nio.file.Files;
import java.nio.file.Path;

public class ProfileCheck {
    static void verify(String link) {
        var p = TsubasaProfile.Companion.parse(link);
        var saved = TsubasaProfile.Companion.fromJson(p.toJson(), p.getName());
        var shared = TsubasaProfile.Companion.parse(saved.share());
        if (!p.toJson().equals(shared.toJson()) || !p.getName().equals(shared.getName()))
            throw new AssertionError("Share round trip");
        var nativeNode = TsubasaProfile.Companion.fromJson(saved.outboundJson(), saved.getName());
        if (!nativeNode.getHost().equals(p.getHost()) || !nativeNode.getPassword().equals(p.getPassword()) ||
            !nativeNode.getIp().equals(nativeNode.tunnelAddress()))
            throw new AssertionError("Invalid native outbound");
    }
    public static void main(String[] args) throws Exception {
        verify("tsubasa://example%2Babc%3A%40@node.example:15300?ip=10.9.0.0%2F24&obfs=tls#Test%20US");
        verify("tsubasa://example@[2001:db8::2]:20000?ip=10.55.0.4/24&obfs=none&paths=1&fec=0#测试");
        for (var s : new String[]{"tsubasa://host:1","tsubasa://p@host:0","tsubasa://p@host:5?paths=99",
                "tsubasa://p@host:123?ip=1.2.3.255/24","tsubasa://x%00@node:12","tsubasa://p@host:12?transport=faketcp"}) {
            try { TsubasaProfile.Companion.parse(s); throw new AssertionError("Invalid link accepted"); }
            catch (IllegalArgumentException expected) {}
        }
        var multi = TsubasaProfile.Companion.parse("tsubasa://demo@node.example:15300?ip=10.9.0.0%2F24&obfs=tls");
        for (int i=0;i<1000;i++) {
            var addr = multi.tunnelAddress();
            int n = Integer.parseInt(addr.substring(7,addr.indexOf('/')));
            if (n<2 || n>254) throw new AssertionError("Invalid address");
        }
        if (args.length > 0) verify(Files.readString(Path.of(args[0])).trim());
        System.out.println("Import, config, share, validation, tunnel IP tests passed.");
    }
}
