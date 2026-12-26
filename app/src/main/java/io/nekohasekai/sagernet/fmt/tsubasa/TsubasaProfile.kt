package io.nekohasekai.sagernet.fmt.tsubasa

import com.google.gson.JsonObject
import com.google.gson.JsonParser
import java.net.IDN
import java.net.URI
import java.net.URLDecoder
import java.net.URLEncoder
import java.security.SecureRandom

/** Profile for the UDP proxy mode of Yamabiko 312.25. Do not log profile data. */
class TsubasaProfile(
    val host: String,
    val port: Int,
    val password: String,
    val name: String,
    val ip: String = "10.9.0.0/24",
    val fec: Boolean = true,
    val paths: Int = 4,
    val tlsPrefix: Boolean = true
) {
    private val authority get() = if (':' in host) "[$host]" else host

    init {
        require(host.isNotBlank() && host.length <= 253)
        if (':' in host) {
            require(host.matches(Regex("[a-fA-F0-9:.]+")) && URI("udp://[$host]:1").host != null)
        } else {
            require(IDN.toASCII(host, IDN.USE_STD3_ASCII_RULES) == host)
        }
        require(port in 1..65535 && paths in 1..16)
        require(password.isNotBlank() && password.length <= 1024 && password.none { it.isISOControl() })
        require(name.length <= 256 && name.none { it.isISOControl() })
        checkNetwork(ip)
    }

    fun toJson(): String = JsonObject().apply {
        addProperty("type", "tsubasa")
        addProperty("server", host)
        addProperty("server_port", port)
        addProperty("password", password)
        addProperty("ip", ip)
        addProperty("fec", fec)
        addProperty("paths", paths)
        addProperty("obfs", if (tlsPrefix) "tls" else "none")
    }.toString()

    fun share(): String = "tsubasa://" + encode(password) + "@$authority:$port" +
        "?ip=" + encode(ip) + "&obfs=" + (if (tlsPrefix) "tls" else "none") +
        "&fec=$fec&paths=$paths#" + encode(name)

    // A network address in a multi-device link means each session needs a free host.
    fun tunnelAddress(): String {
        val (addr, mask) = checkNetwork(ip)
        if ((addr and mask) != 0L) return ip
        val selected = addr + 2 + random.nextInt((mask - 2).toInt())
        return (3 downTo 0).joinToString(".") { ((selected shr (it * 8)) and 255).toString() } +
            "/" + ip.substringAfter('/')
    }

    fun engineConfig(listenPort: Int, mappingPort: Int): String {
        require(listenPort in 1..65535 && mappingPort in 1..65535 && listenPort != mappingPort)
        return """
            mode = "proxy"
            socks-listen = "127.0.0.1:$listenPort"
            exits = ["main=127.0.0.1:$mappingPort"]
            paths = $paths
            tun-addr = "${tunnelAddress()}"
            [fec]
            enabled = $fec
            [obfs]
            enabled = $tlsPrefix
            prefix = "${if (tlsPrefix) "tls" else "none"}"
        """.trimIndent()
    }

    companion object {
        const val KIND = 2
        private val random = SecureRandom()
        private fun encode(s: String) = URLEncoder.encode(s, "UTF-8").replace("+", "%20")
        private fun decode(s: String) = URLDecoder.decode(s.replace("+", "%2B"), "UTF-8")

        private fun checkNetwork(ip: String): Pair<Long, Long> {
            require(ip.matches(Regex("""\d{1,3}(\.\d{1,3}){3}/\d{1,2}""")))
            val bits = ip.substringAfter('/').toInt()
            require(bits in 1..30)
            val addr = ip.substringBefore('/').split('.').fold(0L) { a, part ->
                val octet = part.toInt()
                require(octet in 0..255)
                (a shl 8) + octet
            }
            val mask = (1L shl (32 - bits)) - 1
            require((addr ushr 24) in 1L..223L && (addr ushr 24) != 127L)
            require((addr and mask) != mask)
            return addr to mask
        }

        fun fromJson(raw: String, name: String): TsubasaProfile {
            val o = JsonParser.parseString(raw).asJsonObject
            require(o["type"].asString == "tsubasa")
            return TsubasaProfile(o["server"].asString, o["server_port"].asInt, o["password"].asString,
                name, o["ip"].asString, o["fec"].asBoolean, o["paths"].asInt, o["obfs"].asString == "tls")
        }

        fun parse(text: String): TsubasaProfile {
            require(text.length <= 8192)
            val uri = URI(text.trim().replace(" ", "%20"))
            require(uri.scheme.equals("tsubasa", true) && uri.rawPath.isNullOrEmpty())
            val host = requireNotNull(uri.host).removeSurrounding("[", "]")
            val password = decode(requireNotNull(uri.rawUserInfo))
            val params = uri.rawQuery.orEmpty().split('&').filter { it.isNotBlank() }.associate {
                decode(it.substringBefore('=')) to decode(it.substringAfter('=', ""))
            }
            require(params.getOrDefault("transport", "udp") == "udp")
            require(listOf("via", "also", "look").all { params[it].isNullOrBlank() })
            val obfs = params["obfs"] ?: "none"
            require(obfs == "none" || obfs == "tls")
            val fec = when (params["fec"]) {
                "false", "0" -> false
                "true", "1", null -> true
                else -> error("Invalid FEC")
            }
            return TsubasaProfile(host, uri.port, password, decode(uri.rawFragment.orEmpty()).ifBlank { host },
                params["ip"] ?: "10.9.0.0/24", fec, params["paths"]?.toInt() ?: 4, obfs == "tls")
        }
    }
}
