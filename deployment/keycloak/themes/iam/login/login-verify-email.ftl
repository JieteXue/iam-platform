<#import "template.ftl" as layout>
<@layout.registrationLayout displayMessage=false displayInfo=false; section>
    <#if section = "header">
        ${msg("emailVerifyTitle")}
    <#elseif section = "form">
        <div class="iam-verify">
            <span class="iam-verify__badge" aria-hidden="true">
                <svg viewBox="0 0 64 64" width="72" height="72" fill="none" xmlns="http://www.w3.org/2000/svg">
                    <defs>
                        <linearGradient id="iamMailBg" x1="32" y1="0" x2="32" y2="64" gradientUnits="userSpaceOnUse">
                            <stop stop-color="#4BB2FF"/>
                            <stop offset="1" stop-color="#0A7BEF"/>
                        </linearGradient>
                        <linearGradient id="iamMailPaper" x1="32" y1="20" x2="32" y2="44" gradientUnits="userSpaceOnUse">
                            <stop stop-color="#FFFFFF"/>
                            <stop offset="1" stop-color="#ECECF1"/>
                        </linearGradient>
                    </defs>
                    <rect width="64" height="64" rx="15.5" fill="url(#iamMailBg)"/>
                    <rect x="13.5" y="20" width="37" height="24" rx="4" fill="url(#iamMailPaper)"/>
                    <path d="M15.8 22.9 32 33.6l16.2-10.7" stroke="#CFCFD6" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>
                    <path d="M14.2 40.8 26.5 33.4" stroke="#E4E4EA" stroke-width="1.5" stroke-linecap="round"/>
                    <path d="M49.8 40.8 37.5 33.4" stroke="#E4E4EA" stroke-width="1.5" stroke-linecap="round"/>
                </svg>
            </span>
            <p class="iam-verify__headline">${msg("iamVerifyHeadline")}</p>
            <p class="iam-verify__lede">${msg("iamVerifySentTo")}</p>
            <p class="iam-verify__mail">${(user.email)!''}</p>
            <p class="iam-verify__hint">${msg("iamVerifyHint")}</p>
            <p class="iam-verify__resend">
                <a id="iam-resend-link" class="iam-resend" href="${url.loginAction}">${msg("iamResendEmail")}</a>
                <span id="iam-resend-wait" class="iam-resend__wait" hidden>${msg("iamResendWait")}</span>
            </p>
        </div>
    </#if>
</@layout.registrationLayout>
